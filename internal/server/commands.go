package server

import (
	"context"
	"errors"
	"io"
	"time"

	"andrewka/chat/internal/id"
	"andrewka/chat/internal/message"
	"andrewka/chat/internal/protocol"
	"andrewka/chat/internal/room"
	"andrewka/chat/internal/session"
	"andrewka/chat/internal/user"
)

func (h *connHandler) serveChat(ctx context.Context, s *session.Session, cancel context.CancelFunc) error {
	// One deadline covers negotiation, login and any retries.
	if err := h.conn.SetReadDeadline(time.Now().Add(h.cfg.Timeouts.Name)); err != nil {
		return err
	}
	for ctx.Err() == nil {
		if s.State() == session.StateLoggedIn {
			if err := h.conn.SetReadDeadline(time.Now().Add(h.cfg.Timeouts.Idle)); err != nil {
				return err
			}
		}
		data, err := h.framer.ReadFrame()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		reply, err := h.handleFrame(s, data)
		if err != nil {
			return err
		}
		if err := h.enqueue(reply); err != nil {
			return err
		}
		if s.State() == session.StateClosed {
			return nil
		}
		if reply.Type == protocol.TypeLoginSuccess {
			guest, _ := s.User()
			member := room.Member{SessionID: s.ID(), UserID: guest.ID, DisplayName: string(guest.Name)}
			if !h.chat.Join(member, h.roomSender(h.chat.ID()), cancel) {
				return errors.New("session already joined")
			}
			defer h.chat.Leave(s.ID())
		}
	}
	return ctx.Err()
}

func (h *connHandler) handleFrame(s *session.Session, data []byte) (protocol.Envelope, error) {
	cmd, err := protocol.Decode(data)
	if err != nil {
		return errorResponse(cmd.RequestID, err)
	}
	if cmd.Kind != protocol.KindCommand {
		return errorResponse(cmd.RequestID, protocol.ErrInvalidRequest)
	}
	var reply protocol.Envelope
	if guest, ok := s.User(); ok && cmd.Type == protocol.TypeSendMessage {
		reply, err = h.sendMessage(cmd, guest)
	} else {
		reply, err = s.Handle(cmd)
	}
	if err != nil {
		return errorResponse(cmd.RequestID, err)
	}
	return reply, nil
}

func (h *connHandler) sendMessage(cmd protocol.Envelope, sender user.User) (protocol.Envelope, error) {
	body, err := protocol.SendMessage.Decode(cmd)
	if err != nil {
		return protocol.Envelope{}, err
	}
	if body.RoomID != h.chat.ID() {
		return protocol.RoomNotFound.New(cmd.RequestID, protocol.ErrorPayload{Message: "Комната не существует"})
	}
	mid, err := id.NewPersistent()
	if err != nil {
		return protocol.Envelope{}, err
	}
	msg := message.Msg{ID: mid, CreatedAt: time.Now().UTC(), UserID: sender.ID, From: string(sender.Name), Content: body.Content}
	reply, err := protocol.MessageSent.New(cmd.RequestID, protocol.MessageSentPayload{MessageID: mid, CreatedAt: msg.CreatedAt})
	if err != nil {
		return protocol.Envelope{}, err
	}
	h.chat.Send(msg)
	return reply, nil
}

func (h *connHandler) enqueue(env protocol.Envelope) error {
	data, err := protocol.Encode(env)
	if err != nil {
		return err
	}
	if !h.out.TrySend(data) {
		return errOutboxFull
	}
	return nil
}

func (h *connHandler) roomSender(roomID string) func(message.Msg) bool {
	return func(msg message.Msg) bool {
		event, err := roomEvent(roomID, msg)
		return err == nil && h.enqueue(event) == nil
	}
}

func roomEvent(roomID string, msg message.Msg) (protocol.Envelope, error) {
	switch msg.Kind {
	case message.Online:
		return protocol.RoomInfo.New("", protocol.RoomInfoPayload{RoomID: roomID, Online: msg.OnlineCount})
	case message.Joined, message.Left:
		event := protocol.UserJoined
		if msg.Kind == message.Left {
			event = protocol.UserLeft
		}
		return event.New("", protocol.PresencePayload{RoomID: roomID, UserID: msg.UserID, Name: msg.From})
	case message.Chat:
		return protocol.MessageCreated.New("", protocol.MessageCreatedPayload{RoomID: roomID, MessageID: msg.ID, CreatedAt: msg.CreatedAt, SenderID: msg.UserID, Sender: msg.From, Content: msg.Content})
	default:
		return protocol.Envelope{}, errors.New("unknown room event")
	}
}
