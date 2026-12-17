package server

import (
	"andrewka/chat/internal/message"
	"andrewka/chat/internal/room"
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"syscall"
	"testing"
	"time"
)

func TestPipelinedInput(t *testing.T) {
	srv, err := New(Config{NoTLS: true}, discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	a, b := net.Pipe()
	defer b.Close()
	b.SetDeadline(time.Now().Add(3 * time.Second))
	chat := room.New()
	stop := make(chan struct{})
	go chat.Serve(stop)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(stop)
		srv.handleConn(context.Background(), a, chat)
	}()
	input := bufio.NewReader(b)
	read := func() string {
		t.Helper()
		line, err := input.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var m message.Msg
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatal(err)
		}
		return m.Content
	}
	read()
	if _, err := io.WriteString(b, "   \n Alice \nhello\nworld\n"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Некорректное имя", "Вы Alice@pipe", "В сети 1 пользователей", "Alice@pipe подключился", "hello", "world"} {
		if got := read(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	b.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not exit")
	}
}

func TestShutdown(t *testing.T) {
	cfg := Config{NoTLS: true}
	srv, err := New(cfg, discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	l, err := newListener(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- srv.serve(ctx, l) }()
	for i := 0; i < 2; i++ {
		c, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(3 * time.Second))
		r := bufio.NewReader(c)
		if _, err := r.ReadString('\n'); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err := io.WriteString(c, "Alice\n"); err != nil {
				t.Fatal(err)
			}
			if _, err := r.ReadString('\n'); err != nil {
				t.Fatal(err)
			}
		}
	}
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

func TestDisconnectBeforeName(t *testing.T) {
	server, peer := net.Pipe()
	defer server.Close()
	defer peer.Close()
	peer.SetDeadline(time.Now().Add(3 * time.Second))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	chat := room.New()
	stop := make(chan struct{})
	defer close(stop)
	go chat.Serve(stop)
	observer := room.Member{SessionID: "observer", DisplayName: "Bob@observer"}
	messages := make(chan message.Msg, 4)
	chat.Join(observer, func(m message.Msg) bool {
		select {
		case messages <- m:
			return true
		default:
			return false
		}
	}, func() { t.Error("observer disconnected") })
	<-messages // Initial online count.
	if msg := <-messages; msg.Content != observer.DisplayName+" подключился" {
		t.Fatalf("unexpected join announcement: %v", msg)
	}

	done := make(chan error, 1)
	go func() {
		done <- newConnHandler(server, chat, DefaultConfig().Connection).serve(ctx)
	}()

	if _, err := bufio.NewReader(peer).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	peer.Close()

	select {
	case err := <-done:
		if ctx.Err() != nil {
			t.Fatal("disconnect canceled the parent context")
		}
		if err != io.EOF {
			t.Fatalf("got %v, want io.EOF", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not exit")
	}

	chat.Leave(observer.SessionID)
	select {
	case msg := <-messages:
		t.Fatalf("unexpected announcement: %v", msg)
	default:
	}
}

func TestConnectionTimeouts(t *testing.T) {
	for _, operation := range []string{"handshake", "name", "idle", "write"} {
		t.Run(operation, func(t *testing.T) {
			conn, peer := net.Pipe()
			defer conn.Close()
			defer peer.Close()
			cfg := DefaultConfig().Connection
			const short = 50 * time.Millisecond
			switch operation {
			case "handshake":
				cfg.Timeouts.Handshake = short
				conn = tls.Server(conn, &tls.Config{})
			case "name":
				cfg.Timeouts.Name = short
				go io.Copy(io.Discard, peer)
			case "idle":
				cfg.Timeouts.Idle = short
			case "write":
				cfg.Timeouts.Write = short
			}
			h := newConnHandler(conn, nil, cfg)
			done := make(chan error, 1)
			go func() {
				switch operation {
				case "handshake":
					done <- h.handshake(context.Background())
				case "name":
					done <- h.serve(context.Background())
				case "idle":
					done <- h.readMessages(context.Background(), "Alice@local")
				case "write":
					done <- h.writeFrame([]byte("{}"))
				}
			}()
			select {
			case err := <-done:
				var netErr net.Error
				if !errors.As(err, &netErr) || !netErr.Timeout() {
					t.Fatalf("expected timeout, got %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("configured timeout did not fire")
			}
		})
	}
}

func TestConfiguredLimits(t *testing.T) {
	cfg := Config{NoTLS: true, MaxConnections: 1, Connection: ConnectionConfig{MaxLineBytes: 5}}
	srv, err := New(cfg, discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	l, err := newListener(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.serve(ctx, l) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()

	connect := func() net.Conn {
		t.Helper()
		c, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		if err := c.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
			t.Fatal(err)
		}
		return c
	}
	first := connect()
	reader := bufio.NewReader(first)
	if _, err := reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}

	second := connect()
	if _, err := second.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("second connection: expected EOF, got %v", err)
	}

	// Four bytes plus LF fit. Five bytes plus LF exceed the limit.
	if _, err := io.WriteString(first, "    \n"); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(first, "Alice\n"); err != nil {
		t.Fatal(err)
	}
	// Closing with unread bytes can cause a TCP reset.
	if _, err := reader.ReadByte(); err != io.EOF && !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("oversized name: expected disconnect, got %v", err)
	}
}

func TestConnectionLogs(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		wantWarn bool
	}{
		{"EOF before name", "", false},
		{"name fills scanner buffer", "Alice", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			cfg := Config{NoTLS: true, Connection: ConnectionConfig{MaxLineBytes: 5}}
			srv, err := New(cfg, logger)
			if err != nil {
				t.Fatal(err)
			}
			conn, peer := net.Pipe()
			defer peer.Close()
			peer.SetDeadline(time.Now().Add(3 * time.Second))
			done := make(chan struct{})
			go func() {
				defer close(done)
				srv.handleConn(context.Background(), conn, room.New())
			}()
			if _, err := bufio.NewReader(peer).ReadString('\n'); err != nil {
				t.Fatal(err)
			}
			if tc.input != "" {
				if _, err := io.WriteString(peer, tc.input); err != nil {
					t.Fatal(err)
				}
			}
			peer.Close()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("handler did not exit")
			}

			decoder := json.NewDecoder(&logs)
			check := func(level, msg string) {
				t.Helper()
				var record struct{ Level, Msg, Address, Error string }
				if err := decoder.Decode(&record); err != nil {
					t.Fatal(err)
				}
				if record.Level != level || record.Msg != msg || record.Address != "pipe" || (record.Error != "") != (level == "WARN") {
					t.Fatalf("unexpected log record: %+v", record)
				}
			}
			check("DEBUG", "Клиент подключился")
			if tc.wantWarn {
				check("WARN", "Ошибка соединения")
			}
			check("DEBUG", "Клиент отключился")
			if err := decoder.Decode(new(any)); err != io.EOF {
				t.Fatalf("expected end of logs, got %v", err)
			}
		})
	}
}
