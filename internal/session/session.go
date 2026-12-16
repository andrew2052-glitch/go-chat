// Package session controls command ordering for a single connection.
package session

import (
	"errors"

	"andrewka/chat/internal/id"
	"andrewka/chat/internal/protocol"
)

var (
	ErrUnexpectedCommand = errors.New("unexpected command for current session state")
	ErrSessionClosed     = errors.New("session closed")
)

// Session is owned by one connection handler. Use New to allocate its ID.
type Session struct {
	id      string
	state   State
	version int
}

// New creates a connected session with a fresh UUIDv4.
func New() (*Session, error) {
	sessionID, err := id.NewSession()
	if err != nil {
		return nil, err
	}
	return &Session{id: sessionID, state: StateConnected}, nil
}

// ID returns the session identifier, or an empty string for a zero-value Session.
func (s *Session) ID() string { return s.id }

func (s *Session) State() State { return s.state }

// Version returns zero until a successful handshake.
func (s *Session) Version() int { return s.version }

// Close ends command processing. The caller owns the network connection.
func (s *Session) Close() { s.state = StateClosed }

// Handle processes a decoded command. Send the reply even if it ends the session.
func (s *Session) Handle(cmd protocol.Envelope) (protocol.Envelope, error) {
	switch s.state {
	case StateConnected:
		return s.handleConnected(cmd)
	case StateClosed:
		return protocol.Envelope{}, ErrSessionClosed
	default:
		// Login and authenticated commands are not implemented yet.
		return protocol.Envelope{}, ErrUnexpectedCommand
	}
}

func (s *Session) handleConnected(cmd protocol.Envelope) (protocol.Envelope, error) {
	if cmd.Kind != protocol.KindCommand || cmd.Type != protocol.TypeHello {
		return protocol.Envelope{}, ErrUnexpectedCommand
	}
	reply, err := protocol.ReplyToHello(cmd)
	if err != nil {
		return protocol.Envelope{}, err
	}
	if reply.Type == protocol.TypeUnsupportedVersion {
		s.Close()
		return reply, nil
	}
	welcome, err := protocol.Welcome.Decode(reply)
	if err != nil {
		return protocol.Envelope{}, err
	}
	s.version = welcome.ProtocolVersion
	s.state = StateNegotiated
	return reply, nil
}
