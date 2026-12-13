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
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	handshakeTimeout = 10 * time.Second
	nameTimeout      = 30 * time.Second
	idleTimeout      = 5 * time.Minute
	writeTimeout     = 10 * time.Second
	maxNameRunes     = 32
	maxLineBytes     = 64 * 1024
)

func handleConn(parent context.Context, conn net.Conn, bc *broadcaster.Broadcaster) {
	ctx, cancel := context.WithCancel(parent)
	closed := make(chan struct{})
	context.AfterFunc(ctx, func() {
		conn.Close()
		close(closed)
	})
	defer func() {
		cancel()
		<-closed
	}()
	if err := serveConn(ctx, cancel, conn, bc); err != nil && parent.Err() == nil && err != io.EOF {
		log.Printf("Клиент %s: %v", conn.RemoteAddr(), err)
	}
}

func serveConn(ctx context.Context, cancel context.CancelFunc, conn net.Conn, bc *broadcaster.Broadcaster) error {
	if secure, ok := conn.(*tls.Conn); ok {
		handshake, finish := context.WithTimeout(ctx, handshakeTimeout)
		err := secure.HandshakeContext(handshake)
		finish()
		if err != nil {
			return err
		}
	}
	input := bufio.NewScanner(conn)
	input.Buffer(nil, maxLineBytes)
	encoder := json.NewEncoder(conn)
	write := func(m message.Msg) error {
		if err := conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
			return err
		}
		return encoder.Encode(m)
	}
	if err := conn.SetReadDeadline(time.Now().Add(nameTimeout)); err != nil {
		return err
	}
	prompt := "Введите свое имя"
	var name string
	for {
		if err := write(message.Msg{From: "Server", Content: prompt}); err != nil {
			return err
		}
		if !input.Scan() {
			return input.Err()
		}
		name = strings.TrimSpace(input.Text())
		if name != "" && utf8.ValidString(name) && utf8.RuneCountInString(name) <= maxNameRunes && strings.IndexFunc(name, unicode.IsControl) < 0 {
			break
		}
		prompt = "Некорректное имя"
	}
	c := client.New(client.Addr(conn.RemoteAddr().String()), name, cancel)
	if err := write(message.Msg{From: "Server", Content: "Вы " + c.Fullname()}); err != nil {
		return err
	}
	bc.Messages <- message.Msg{From: "Server", Content: c.Fullname() + " подключился"}
	bc.Entering <- c
	done := make(chan struct{})
	go func() {
		defer close(done)
		for m := range c.InMsg {
			if ctx.Err() != nil {
				return
			}
			if err := write(m); err != nil {
				cancel()
				return
			}
		}
	}()
	defer func() {
		cancel()
		bc.Leaving <- c
		bc.Messages <- message.Msg{From: "Server", Content: c.Fullname() + " отключился"}
		<-done
	}()
	for ctx.Err() == nil {
		if err := conn.SetReadDeadline(time.Now().Add(idleTimeout)); err != nil {
			return err
		}
		if !input.Scan() {
			return input.Err()
		}
		bc.Messages <- message.Msg{From: c.Fullname(), Content: input.Text()}
	}
	return nil
}
