package session_test

import (
	"errors"
	"testing"

	"andrewka/chat/internal/protocol"
	"andrewka/chat/internal/session"

	"github.com/google/uuid"
)

func newSession(t *testing.T) *session.Session {
	t.Helper()
	s, err := session.New()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSessionID(t *testing.T) {
	s := newSession(t)
	initial := s.ID()
	u, err := uuid.Parse(initial)
	if err != nil || u.Version() != 4 || u.Variant() != uuid.RFC4122 {
		t.Fatalf("expected UUIDv4, got %q", initial)
	}
	if newSession(t).ID() == initial {
		t.Fatal("two sessions share an ID")
	}
	if _, err := s.Handle(hello(t, 1)); err != nil {
		t.Fatal(err)
	}
	if s.ID() != initial {
		t.Fatal("handshake changed session ID")
	}
	s.Close()
	if s.ID() != initial {
		t.Fatal("closing changed session ID")
	}
}

func hello(t *testing.T, versions ...int) protocol.Envelope {
	t.Helper()
	cmd, err := protocol.Hello.New("007", protocol.HelloPayload{SupportedVersions: versions})
	if err != nil {
		t.Fatal(err)
	}
	return cmd
}

func TestHandshake(t *testing.T) {
	s := newSession(t)
	if s.State() != session.StateConnected || s.Version() != 0 {
		t.Fatal("unexpected initial session")
	}
	cmd := hello(t, 2, 1)
	reply, err := s.Handle(cmd)
	if err != nil || reply.Type != protocol.TypeWelcome || reply.RequestID != "007" || s.State() != session.StateNegotiated || s.Version() != 1 {
		t.Fatalf("handshake: %+v, %+v, %v", s, reply, err)
	}
	if _, err := s.Handle(cmd); !errors.Is(err, session.ErrUnexpectedCommand) || s.State() != session.StateNegotiated || s.Version() != 1 {
		t.Fatalf("repeated hello: %+v, %v", s, err)
	}
}

func TestUnsupportedVersionEndsSession(t *testing.T) {
	s := newSession(t)
	reply, err := s.Handle(hello(t, 2))
	if err != nil || reply.Type != protocol.TypeUnsupportedVersion || reply.RequestID != "007" || s.State() != session.StateClosed || s.Version() != 0 {
		t.Fatalf("incompatible version: %+v, %+v, %v", s, reply, err)
	}
	if _, err := s.Handle(hello(t, 1)); !errors.Is(err, session.ErrSessionClosed) {
		t.Fatalf("closed session: %v", err)
	}
}

func TestRejectedCommandsAllowRetry(t *testing.T) {
	s := newSession(t)
	send := protocol.Envelope{Kind: protocol.KindCommand, Type: protocol.TypeSendMessage, RequestID: "1", Payload: []byte("{}")}
	if _, err := s.Handle(send); !errors.Is(err, session.ErrUnexpectedCommand) {
		t.Fatalf("early send: %v", err)
	}
	cmd := hello(t, 1)
	cmd.Payload = []byte(`{"supported_versions":[]}`)
	var failure *protocol.ValidationError
	if _, err := s.Handle(cmd); !errors.As(err, &failure) || s.State() != session.StateConnected || s.Version() != 0 {
		t.Fatalf("invalid hello: %+v, %v", s, err)
	}
	if _, err := s.Handle(hello(t, 1)); err != nil {
		t.Fatal(err)
	}
}

func TestClose(t *testing.T) {
	s := newSession(t)
	s.Close()
	s.Close()
	if _, err := s.Handle(hello(t, 1)); !errors.Is(err, session.ErrSessionClosed) {
		t.Fatalf("closed session: %v", err)
	}
}

func TestGuestLogin(t *testing.T) {
	s := newSession(t)
	cmd, err := protocol.Login.New("002", protocol.LoginPayload{Name: "  Анна  "})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Handle(cmd); !errors.Is(err, session.ErrUnexpectedCommand) || s.State() != session.StateConnected {
		t.Fatalf("login before hello: %v", err)
	}
	if _, err := s.Handle(hello(t, 1)); err != nil {
		t.Fatal(err)
	}
	invalid := cmd
	invalid.Payload = []byte(`{"name":"A\tB"}`)
	_, err = s.Handle(invalid)
	var failure *protocol.ValidationError
	if !errors.As(err, &failure) || failure.Code != protocol.CodeInvalidName || s.State() != session.StateNegotiated {
		t.Fatalf("invalid login: %v", err)
	}
	if _, ok := s.User(); ok {
		t.Fatal("invalid login assigned a user")
	}

	reply, err := s.Handle(cmd)
	if err != nil {
		t.Fatal(err)
	}
	body, err := protocol.LoginSuccess.Decode(reply)
	if err != nil {
		t.Fatal(err)
	}
	guest, ok := s.User()
	if !ok || s.State() != session.StateLoggedIn || reply.RequestID != "002" || body.SessionID != s.ID() || body.UserID != guest.ID || body.Name != "Анна" || guest.Name != "Анна" {
		t.Fatalf("unexpected login: %+v, %+v", guest, reply)
	}
	other, err := protocol.Login.New("003", protocol.LoginPayload{Name: "Bob"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Handle(other); !errors.Is(err, session.ErrUnexpectedCommand) {
		t.Fatalf("second login: %v", err)
	}
	if current, ok := s.User(); !ok || current != guest {
		t.Fatal("second login replaced the guest")
	}
	s.Close()
	if _, ok := s.User(); ok {
		t.Fatal("closed session still logged in")
	}
}
