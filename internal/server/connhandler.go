package server

import (
	"andrewka/chat/internal/framing"
	"andrewka/chat/internal/message"
	"andrewka/chat/internal/room"
	"andrewka/chat/internal/session"

	"context"
	"crypto/tls"
	"errors"

	"net"
	"time"
)

// Allow a full history, live traffic, the login response and the online count.
const outboxCapacity = 2*message.HistorySize + 2

var errOutboxFull = errors.New("outgoing queue full or closed")

type connHandler struct {
	conn   net.Conn
	chat   *room.Room
	framer Framer
	cfg    ConnectionConfig
	out    *outbox
}

func newConnHandler(conn net.Conn, chat *room.Room, cfg ConnectionConfig) *connHandler {
	return &connHandler{
		conn:   conn,
		chat:   chat,
		framer: framing.NewLineFramer(conn, cfg.MaxLineBytes),
		cfg:    cfg,
		out:    newOutbox(outboxCapacity),
	}
}

func (h *connHandler) serve(parent context.Context) error {
	ctx, stop := context.WithCancelCause(parent)
	cancel := func() { stop(nil) }
	connClosed := make(chan struct{})
	context.AfterFunc(ctx, func() {
		h.conn.Close()
		close(connClosed)
	})
	defer func() {
		cancel()
		<-connClosed
	}()

	if err := h.handshake(ctx); err != nil {
		return err
	}

	s, err := session.New()
	if err != nil {
		return err
	}
	defer s.Close()

	go func() {
		if err := h.out.writeLoop(ctx, h.writeFrame); err != nil {
			stop(err)
		}
	}()
	defer func() {
		cancel()
		h.out.Wait()
	}()

	err = h.serveChat(ctx, s, cancel)
	// A failed write closes the connection and can also cause a read error.
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	if err != nil {
		return err
	}
	return h.drain(ctx)
}

// drain bounds the total wait, even though each frame has its own write deadline.
func (h *connHandler) drain(ctx context.Context) error {
	h.out.close()
	timer := time.NewTimer(h.cfg.Timeouts.Write)
	defer timer.Stop()
	select {
	case <-h.out.Done():
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return h.out.Wait()
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-timer.C:
		return context.DeadlineExceeded
	}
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

func (h *connHandler) writeFrame(data []byte) error {
	if err := h.conn.SetWriteDeadline(time.Now().Add(h.cfg.Timeouts.Write)); err != nil {
		return err
	}
	return h.framer.WriteFrame(data)
}
