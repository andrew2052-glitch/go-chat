package server

import (
	"andrewka/chat/broadcaster"
	"andrewka/chat/client"
	"andrewka/chat/message"
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"log"
	"net"
	"time"
)

const (
	handshakeTimeout = 10 * time.Second
	nameTimeout      = 30 * time.Second
	idleTimeout      = 5 * time.Minute
	writeTimeout     = 10 * time.Second
	maxLineBytes     = 64 * 1024
)

type connHandler struct {
	conn    net.Conn
	bc      *broadcaster.Broadcaster
	input   *bufio.Scanner
	encoder *json.Encoder
}

func newConnHandler(conn net.Conn, bc *broadcaster.Broadcaster) *connHandler {
	input := bufio.NewScanner(conn)
	input.Buffer(nil, maxLineBytes)

	return &connHandler{
		conn:    conn,
		bc:      bc,
		input:   input,
		encoder: json.NewEncoder(conn),
	}
}

func handleConn(ctx context.Context, conn net.Conn, bc *broadcaster.Broadcaster) {
	h := newConnHandler(conn, bc)
	if err := h.serve(ctx); err != nil && ctx.Err() == nil && err != io.EOF {
		log.Printf("Клиент %s: %v", conn.RemoteAddr(), err)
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

	name, err := h.readClientName()
	if err != nil {
		return err
	}

	c := client.New(client.Addr(h.conn.RemoteAddr().String()), name, cancel)
	if err := h.writeMessage(message.Msg{From: "Server", Content: "Вы " + c.Fullname()}); err != nil {
		return err
	}
	h.bc.Messages <- message.Msg{From: "Server", Content: c.Fullname() + " подключился"}
	h.bc.Entering <- c

	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := h.writeMessages(ctx, c); err != nil {
			cancel()
		}
	}()

	defer func() {
		cancel()
		h.bc.Leaving <- c
		h.bc.Messages <- message.Msg{From: "Server", Content: c.Fullname() + " отключился"}
		<-done
	}()

	return h.readMessages(ctx, c)
}

func (h *connHandler) readMessages(ctx context.Context, c *client.Client) error {
	for ctx.Err() == nil {
		if err := h.conn.SetReadDeadline(time.Now().Add(idleTimeout)); err != nil {
			return err
		}

		if !h.input.Scan() {
			return h.input.Err()
		}

		h.bc.Messages <- message.Msg{
			From:    c.Fullname(),
			Content: h.input.Text(),
		}
	}

	return nil
}

func (h *connHandler) handshake(ctx context.Context) error {
	conn, ok := h.conn.(*tls.Conn)
	if !ok {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()

	return conn.HandshakeContext(ctx)
}

func (h *connHandler) readClientName() (client.Name, error) {
	if err := h.conn.SetReadDeadline(time.Now().Add(nameTimeout)); err != nil {
		return "", err
	}

	prompt := "Введите свое имя"
	for {
		if err := h.writeMessage(message.Msg{From: "Server", Content: prompt}); err != nil {
			return "", err
		}
		if !h.input.Scan() {
			if err := h.input.Err(); err != nil {
				return "", err
			}
			return "", io.EOF
		}

		name, err := client.ParseName(h.input.Text())
		if err == nil {
			return name, nil
		}
		prompt = "Некорректное имя"
	}
}

func (h *connHandler) writeMessages(ctx context.Context, c *client.Client) error {
	for msg := range c.InMsg {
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
	if err := h.conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return err
	}

	return h.encoder.Encode(m)
}
