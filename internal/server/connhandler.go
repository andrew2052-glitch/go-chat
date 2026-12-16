package server

import (
	"andrewka/chat/internal/framing"
	"andrewka/chat/internal/message"
	"andrewka/chat/internal/room"
	"andrewka/chat/internal/session"
	"andrewka/chat/internal/user"
	"context"
	"crypto/tls"
	"io"
	"net"
	"time"
)

type connHandler struct {
	conn   net.Conn
	chat   *room.Room
	framer Framer
	cfg    ConnectionConfig
}

func newConnHandler(conn net.Conn, chat *room.Room, cfg ConnectionConfig) *connHandler {
	return &connHandler{
		conn:   conn,
		chat:   chat,
		framer: framing.NewLineFramer(conn, cfg.MaxLineBytes),
		cfg:    cfg,
	}
}

func (h *connHandler) serve(parent context.Context) error {
	ctx, cancel := context.WithCancel(parent)
	closed := make(chan struct{})
	context.AfterFunc(ctx, func() {
		h.conn.Close()
		close(closed)
	})
	defer func() {
		cancel()
		<-closed
	}()

	if err := h.handshake(ctx); err != nil {
		return err
	}

	s, err := session.New()
	if err != nil {
		return err
	}
	defer s.Close()

	name, err := h.readClientName()
	if err != nil {
		return err
	}

	member := room.Member{
		SessionID:   s.ID(),
		DisplayName: string(name) + "@" + h.conn.RemoteAddr().String(),
	}
	if err := h.writeMessage(message.Msg{From: "Server", Content: "Вы " + member.DisplayName}); err != nil {
		return err
	}
	messages := h.chat.Join(member, cancel)

	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := h.writeMessages(ctx, messages); err != nil {
			cancel()
		}
	}()

	defer func() {
		cancel()
		h.chat.Leave(s.ID())
		<-done
	}()

	return h.readMessages(ctx, member.DisplayName)
}

func (h *connHandler) readMessages(ctx context.Context, sender string) error {
	for ctx.Err() == nil {
		if err := h.conn.SetReadDeadline(time.Now().Add(h.cfg.Timeouts.Idle)); err != nil {
			return err
		}

		data, err := h.framer.ReadFrame()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		h.chat.Send(message.Msg{
			From:    sender,
			Content: string(data),
		})
	}

	return nil
}

func (h *connHandler) handshake(ctx context.Context) error {
	conn, ok := h.conn.(*tls.Conn)
	if !ok {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, h.cfg.Timeouts.Handshake)
	defer cancel()

	return conn.HandshakeContext(ctx)
}

func (h *connHandler) readClientName() (user.Name, error) {
	if err := h.conn.SetReadDeadline(time.Now().Add(h.cfg.Timeouts.Name)); err != nil {
		return "", err
	}

	prompt := "Введите свое имя"
	for {
		if err := h.writeMessage(message.Msg{From: "Server", Content: prompt}); err != nil {
			return "", err
		}
		data, err := h.framer.ReadFrame()
		if err != nil {
			return "", err
		}

		name, err := user.ParseName(string(data))
		if err == nil {
			return name, nil
		}
		prompt = "Некорректное имя"
	}
}

func (h *connHandler) writeMessages(ctx context.Context, messages <-chan message.Msg) error {
	for msg := range messages {
		if ctx.Err() != nil {
			return nil
		}

		if err := h.writeMessage(msg); err != nil {
			return err
		}
	}

	return nil
}

func (h *connHandler) writeMessage(m message.Msg) error {
	if err := h.conn.SetWriteDeadline(time.Now().Add(h.cfg.Timeouts.Write)); err != nil {
		return err
	}

	data, err := m.Marshal()
	if err != nil {
		return err
	}
	return h.framer.WriteFrame(data)
}
