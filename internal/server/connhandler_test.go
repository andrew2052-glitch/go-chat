package server

import (
	"andrewka/chat/internal/message"
	"andrewka/chat/internal/protocol"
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
	chat := room.New(testRoomID)
	stop := make(chan struct{})
	go chat.Serve(stop)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(stop)
		srv.handleConn(context.Background(), a, chat)
	}()
	client := newWire(t, b)
	client.write(t, "Alice", loginLine, helloLine, badLogin, loginLine)
	for _, typ := range []protocol.Type{protocol.TypeInvalidRequest, protocol.TypeUnexpectedCommand, protocol.TypeWelcome, protocol.TypeInvalidPayload, protocol.TypeLoginSuccess, protocol.TypeRoomInfo, protocol.TypeUserJoined} {
		client.read(t, typ)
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
		client := newWire(t, c)
		if i == 0 {
			client.login(t, "Ann")
		} else {
			client.write(t, helloLine)
			client.read(t, protocol.TypeWelcome)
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

func TestDisconnectBeforeLogin(t *testing.T) {
	server, peer := net.Pipe()
	defer server.Close()
	defer peer.Close()
	peer.SetDeadline(time.Now().Add(3 * time.Second))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	chat := room.New(testRoomID)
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
	if msg := <-messages; msg.Kind != message.Joined || msg.From != observer.DisplayName {
		t.Fatalf("unexpected join announcement: %v", msg)
	}

	done := make(chan error, 1)
	go func() {
		done <- newConnHandler(server, chat, DefaultConfig().Connection).serve(ctx)
	}()

	client := newWire(t, peer)
	client.write(t, helloLine)
	client.read(t, protocol.TypeWelcome)
	peer.Close()

	select {
	case err := <-done:
		if ctx.Err() != nil {
			t.Fatal("disconnect canceled the parent context")
		}
		if err != nil {
			t.Fatalf("got %v, want clean disconnect", err)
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
			chat := room.New(testRoomID)
			stop := make(chan struct{})
			defer close(stop)
			go chat.Serve(stop)
			h := newConnHandler(conn, chat, cfg)
			done := make(chan error, 1)
			go func() {
				switch operation {
				case "handshake":
					done <- h.handshake(context.Background())
				case "name":
					done <- h.serve(context.Background())
				case "idle":
					done <- h.serve(context.Background())
				case "write":
					done <- h.writeFrame([]byte("{}"))
				}
			}()
			if operation == "idle" {
				newWire(t, peer).login(t, "Ann")
			}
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
	if _, err := io.WriteString(first, "{}\n"); err != nil {
		t.Fatal(err)
	}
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
		t.Fatalf("oversized frame: expected disconnect, got %v", err)
	}
}

func TestConnectionLogs(t *testing.T) {
	for _, tc := range []struct {
		name     string
		input    string
		wantWarn bool
	}{
		{"EOF before login", "", false},
		{"frame fills scanner buffer", "Alice", true},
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
				srv.handleConn(context.Background(), conn, room.New(testRoomID))
			}()
			client := newWire(t, peer)
			client.write(t, "{}")
			client.read(t, protocol.TypeInvalidRequest)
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

func TestDrainAfterHalfClose(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	peer, err := net.DialTimeout("tcp", listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	peer.SetDeadline(time.Now().Add(3 * time.Second))
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	chat := room.New(testRoomID)
	stop := make(chan struct{})
	defer close(stop)
	go chat.Serve(stop)
	h := newConnHandler(conn, chat, DefaultConfig().Connection)
	done := make(chan error, 1)
	go func() { done <- h.serve(context.Background()) }()
	client := newWire(t, peer)
	rid := client.login(t, "Ann")
	client.send(t, rid, "first")
	client.send(t, rid, "last")
	if err := peer.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	var got []string
	for {
		line, err := client.r.ReadBytes('\n')
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		env, err := protocol.Decode(line)
		if err != nil {
			t.Fatal(err)
		}
		if env.Type == protocol.TypeMessageCreated {
			m, err := protocol.MessageCreated.Decode(env)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, m.Content)
		}
	}
	if len(got) != 2 || got[0] != "first" || got[1] != "last" {
		t.Fatalf("received %q", got)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestDrainInterrupted(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
	}{
		{"timeout", context.DeadlineExceeded}, {"cancel", context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cfg := DefaultConfig().Connection
			cfg.Timeouts.Write = 50 * time.Millisecond
			h := newConnHandler(nil, nil, cfg)
			h.out.TrySend([]byte("last"))
			started := make(chan struct{})
			go h.out.writeLoop(ctx, func([]byte) error { close(started); <-ctx.Done(); return ctx.Err() })
			<-started
			if tc.want == context.Canceled {
				cancel()
			}
			if err := h.drain(ctx); !errors.Is(err, tc.want) {
				t.Fatalf("drain: got %v, want %v", err, tc.want)
			}
			cancel()
			if err := h.out.Wait(); !errors.Is(err, context.Canceled) {
				t.Fatalf("writer: %v", err)
			}
		})
	}
}

type failingWriterConn struct {
	net.Conn
	err error
}

func (c failingWriterConn) Write([]byte) (int, error) { return 0, c.err }

func TestServePreservesWriteError(t *testing.T) {
	conn, peer := net.Pipe()
	defer peer.Close()
	defer conn.Close()
	failure := errors.New("write failed")
	h := newConnHandler(failingWriterConn{conn, failure}, nil, DefaultConfig().Connection)
	go io.WriteString(peer, helloLine+"\n")
	if err := h.serve(context.Background()); !errors.Is(err, failure) {
		t.Fatalf("serve: got %v, want %v", err, failure)
	}
	if err := h.out.Wait(); !errors.Is(err, failure) {
		t.Fatalf("writer: %v", err)
	}
}
