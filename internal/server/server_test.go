package server

import (
	"andrewka/chat/internal/message"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestNewRejectsNilLogger(t *testing.T) {
	if _, err := New(Config{NoTLS: true}, nil); err == nil {
		t.Fatal("accepted nil logger")
	}
}

func TestLocalListener(t *testing.T) {
	l, err := newListener(Config{NoTLS: true})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if !l.Addr().(*net.TCPAddr).IP.IsLoopback() {
		t.Fatalf("expected loopback, got %s", l.Addr())
	}
}

func TestNewRejectsInvalidConfig(t *testing.T) {
	if _, err := New(Config{NoTLS: true, CertFile: "cert.pem"}, discardLogger()); err == nil {
		t.Fatal("accepted conflicting TLS settings")
	}
}

func TestIndependentServersAndRestart(t *testing.T) {
	newServer := func() *Server {
		t.Helper()
		srv, err := New(Config{NoTLS: true}, discardLogger())
		if err != nil {
			t.Fatal(err)
		}
		return srv
	}
	first, second := newServer(), newServer()

	// Bind before serving so the client can use the OS-assigned port.
	start := func(srv *Server) (send func(string), stop func()) {
		t.Helper()
		l, err := newListener(srv.cfg)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		done := make(chan error, 1)
		go func() { done <- srv.serve(ctx, l) }()
		c, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		if err := c.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		decoder := json.NewDecoder(c)
		read := func() string {
			t.Helper()
			var m message.Msg
			if err := decoder.Decode(&m); err != nil {
				t.Fatal(err)
			}
			return m.Content
		}
		write := func(line string) {
			t.Helper()
			if _, err := io.WriteString(c, line+"\n"); err != nil {
				t.Fatal(err)
			}
		}
		read() // Name prompt.
		write("Alice")
		read() // Welcome.
		read() // Online count.
		read() // Own join announcement should be the only history entry.
		send = func(text string) {
			t.Helper()
			write(text)
			if got := read(); got != text {
				t.Fatalf("got %q, want %q", got, text)
			}
		}
		stop = func() {
			t.Helper()
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("shutdown blocked")
			}
		}
		return send, stop
	}

	sendA, stopA := start(first)
	sendB, stopB := start(second)
	sendA("before restart")
	stopA()
	sendB("still running")
	sendA, stopA = start(first)
	sendA("after restart")
	stopA()
	stopB()
}
