package server

import (
	"andrewka/chat/broadcaster"
	"andrewka/chat/client"
	"andrewka/chat/message"
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"testing"
	"time"
)

func TestPipelinedInput(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	b.SetDeadline(time.Now().Add(3 * time.Second))
	bc := broadcaster.New()
	stop := make(chan struct{})
	go bc.Serve(stop)
	done := make(chan struct{})
	go func() { defer close(done); defer close(stop); handleConn(context.Background(), a, bc) }()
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
	l, err := newListener(0, "", "", true)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, l) }()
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
	bc := broadcaster.New()
	stop := make(chan struct{})
	defer close(stop)
	go bc.Serve(stop)
	observer := client.New("observer", "Bob", func() {})
	bc.Register(observer)
	<-observer.InMsg // Initial online count.
	if msg := <-observer.InMsg; msg.Content != observer.Fullname()+" подключился" {
		t.Fatalf("unexpected join announcement: %v", msg)
	}

	done := make(chan error, 1)
	go func() {
		done <- newConnHandler(server, bc).serve(ctx)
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

	bc.Unregister(observer)
	for msg := range observer.InMsg {
		t.Fatalf("unexpected announcement: %v", msg)
	}
}
