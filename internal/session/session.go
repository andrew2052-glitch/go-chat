// Package session controls command ordering for a single connection.
package session

import (
	"errors"

	"andrewka/chat/internal/protocol"
)

var (
	ErrUnexpectedCommand = errors.New("unexpected command for current session state")
	ErrSessionClosed     = errors.New("session closed")
)

// Session is owned by one connection handler. Its zero value is connected.
type Session struct {
	state   State
	version int
}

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
