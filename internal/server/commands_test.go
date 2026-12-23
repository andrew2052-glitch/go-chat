package server

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"andrewka/chat/internal/protocol"
)

const (
	testRoomID = "01945f12-2a80-7000-8000-0123456789ab"
	helloLine  = `{"kind":"command","type":"hello","request_id":"001","payload":{"supported_versions":[1]}}`
	loginLine  = `{"kind":"command","type":"login","request_id":"002","payload":{"name":"Alice"}}`
	badLogin   = `{"kind":"command","type":"login","request_id":"bad","payload":{"name":" "}}`
)

type wire struct {
	net.Conn
	r      *bufio.Reader
	seq    int
	userID string
}

func newWire(t *testing.T, c net.Conn) *wire {
	t.Helper()
	if err := c.SetDeadline(time.Now().Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return &wire{Conn: c, r: bufio.NewReader(c)}
}

func (c *wire) write(t *testing.T, lines ...string) {
	t.Helper()
	if _, err := io.WriteString(c, strings.Join(lines, "\n")+"\n"); err != nil {
		t.Fatal(err)
	}
}

func (c *wire) read(t *testing.T, types ...protocol.Type) protocol.Envelope {
	t.Helper()
	line, err := c.r.ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	env, err := protocol.Decode(line)
	if err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	for _, typ := range types {
		if env.Type == typ {
			return env
		}
	}
	t.Fatalf("want %v, got %s", types, line)
	return env
}

func (c *wire) login(t *testing.T, name string) string {
	t.Helper()
	c.write(t, helloLine, strings.Replace(loginLine, "Alice", name, 1))
	c.read(t, protocol.TypeWelcome)
	guest, err := protocol.LoginSuccess.Decode(c.read(t, protocol.TypeLoginSuccess))
	if err != nil || guest.Name != name {
		t.Fatalf("login: %+v %v", guest, err)
	}
	c.userID = guest.UserID
	info, err := protocol.RoomInfo.Decode(c.read(t, protocol.TypeRoomInfo))
	if err != nil {
		t.Fatal(err)
	}
	return info.RoomID
}

func (c *wire) send(t *testing.T, rid, text string) {
	t.Helper()
	c.seq++
	cmd, err := protocol.SendMessage.New(fmt.Sprint(c.seq), protocol.SendMessagePayload{RoomID: rid, Content: text})
	if err != nil {
		t.Fatal(err)
	}
	data, err := protocol.Encode(cmd)
	if err != nil {
		t.Fatal(err)
	}
	c.write(t, string(data))
}

func (c *wire) confirm(t *testing.T) (protocol.MessageSentPayload, protocol.MessageCreatedPayload) {
	t.Helper()
	var sent protocol.MessageSentPayload
	var created protocol.MessageCreatedPayload
	for range 2 {
		env := c.read(t, protocol.TypeMessageSent, protocol.TypeMessageCreated)
		var err error
		if env.Type == protocol.TypeMessageSent {
			if env.RequestID != fmt.Sprint(c.seq) {
				t.Fatalf("wrong request ID %s", env.RequestID)
			}
			sent, err = protocol.MessageSent.Decode(env)
		} else {
			created, err = protocol.MessageCreated.Decode(env)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if sent.MessageID == "" || sent.MessageID != created.MessageID || !sent.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("mismatch: %+v %+v", sent, created)
	}
	return sent, created
}

func TestChatNDJSON(t *testing.T) {
	srv, err := New(Config{NoTLS: true}, discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	l, err := newListener(srv.cfg)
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
	dial := func() *wire {
		c, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return newWire(t, c)
	}
	old := dial()
	old.write(t, strings.Replace(helloLine, "[1]", "[99]", 1), loginLine)
	old.read(t, protocol.TypeUnsupportedVersion)
	if _, err := old.r.ReadByte(); err != io.EOF {
		t.Fatalf("expected EOF after version error, got %v", err)
	}
	a, b := dial(), dial()
	rid := a.login(t, "Alice")
	a.read(t, protocol.TypeUserJoined)
	if b.login(t, "Alice") != rid {
		t.Fatal("different room IDs")
	}
	if a.userID == b.userID {
		t.Fatal("same name resulted in shared identity")
	}
	checkJoin := func(c *wire, wantID string) {
		t.Helper()
		joined, err := protocol.UserJoined.Decode(c.read(t, protocol.TypeUserJoined))
		if err != nil || joined.UserID != wantID || joined.Name != "Alice" {
			t.Fatalf("join: %+v, want %s, %v", joined, wantID, err)
		}
	}
	checkJoin(a, b.userID)
	checkJoin(b, a.userID)
	checkJoin(b, b.userID)
	a.write(t, `{"type":42,"request_id":"007"}`, strings.Replace(loginLine, "Alice", "\xff", 1))
	for _, want := range []string{"007", ""} {
		if got := a.read(t, protocol.TypeInvalidRequest).RequestID; got != want {
			t.Fatalf("request ID = %q, want %q", got, want)
		}
	}
	a.send(t, testRoomID, "wrong room")
	a.read(t, protocol.TypeRoomNotFound)
	const text = "Привет!\nКак дела?"
	a.send(t, rid, text)
	_, created := a.confirm(t)
	check := func(c *wire) {
		event, err := protocol.MessageCreated.Decode(c.read(t, protocol.TypeMessageCreated))
		if err != nil || event != created || event.SenderID != a.userID || event.Sender != "Alice" || event.Content != text || event.RoomID != rid {
			t.Fatalf("delivery: %+v %v", event, err)
		}
	}
	check(b)
	b.Close()
	left, err := protocol.UserLeft.Decode(a.read(t, protocol.TypeUserLeft))
	if err != nil || left.Name != "Alice" || left.UserID != b.userID {
		t.Fatalf("departure: %+v %v", left, err)
	}
	late := dial()
	late.login(t, "Ann")
	checkJoin(late, a.userID)
	checkJoin(late, b.userID)
	check(late)
}
