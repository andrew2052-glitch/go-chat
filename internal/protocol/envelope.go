// Package protocol defines the JSON messages exchanged by chat clients and servers.
package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

type Kind string

const (
	KindCommand  Kind = "command"
	KindResponse Kind = "response"
	KindEvent    Kind = "event"
	KindError    Kind = "error"
)

type Type string

const (
	TypeRoomInfo           Type = "room_info"
	TypeUserJoined         Type = "user_joined"
	TypeUserLeft           Type = "user_left"
	TypeHello              Type = "hello"
	TypeWelcome            Type = "welcome"
	TypeLogin              Type = "login"
	TypeLoginSuccess       Type = "login_success"
	TypeUnsupportedVersion Type = "unsupported_version"
	TypeSendMessage        Type = "send_message"
	TypeMessageSent        Type = "message_sent"
	TypeMessageCreated     Type = "message_created"
	TypeRoomNotFound       Type = "room_not_found"
	TypeInvalidRequest     Type = "invalid_request"
	TypeInvalidPayload     Type = "invalid_payload"
	TypeUnknownCommand     Type = "unknown_command"
	TypeUnexpectedCommand  Type = "unexpected_command"
)

// Envelope carries one command, response, event or error. Payload is decoded
// into the corresponding Go type after the receiver dispatches on Type.
type Envelope struct {
	Kind      Kind            `json:"kind"`
	Type      Type            `json:"type"`
	RequestID string          `json:"request_id,omitempty"`
	Payload   json.RawMessage `json:"payload"`
}

var errUnknownType = errors.New("unknown type")

func (e Envelope) Validate() error {
	switch e.Kind {
	case KindCommand, KindResponse:
		if strings.TrimSpace(e.RequestID) == "" {
			return errors.New("request_id is required for commands and responses")
		}
	case KindEvent:
		if e.RequestID != "" {
			return errors.New("events cannot carry request_id")
		}
	case KindError:
		if e.RequestID != "" && strings.TrimSpace(e.RequestID) == "" {
			return errors.New("request_id cannot be blank")
		}
	default:
		return fmt.Errorf("unknown kind %q", e.Kind)
	}

	data := bytes.TrimSpace(e.Payload)
	if len(data) == 0 || data[0] != '{' || !json.Valid(data) {
		return errors.New("payload must be a JSON object")
	}
	if strings.TrimSpace(string(e.Type)) == "" {
		return errors.New("type is required")
	}
	expected := e.Type.kind()
	if expected == "" {
		return fmt.Errorf("%w %q", errUnknownType, e.Type)
	}
	if e.Kind != expected {
		return fmt.Errorf("type %q requires kind %q", e.Type, expected)
	}
	return nil
}

// Decode parses a single frame and validates its envelope. On a validation
// error the returned envelope may still contain the original request ID.
func Decode(data []byte) (Envelope, error) {
	if !utf8.Valid(data) {
		return Envelope{}, fmt.Errorf("%w: invalid UTF-8", ErrInvalidRequest)
	}
	var e Envelope
	// Distinguish an omitted request_id from an explicit null or empty string.
	wire := struct {
		*Envelope
		ID json.RawMessage `json:"request_id"`
	}{Envelope: &e}
	// A type mismatch can leave a valid request ID in the decoded fields.
	decodeErr := json.Unmarshal(data, &wire)
	if wire.ID != nil {
		if err := json.Unmarshal(wire.ID, &e.RequestID); err != nil {
			return Envelope{}, fmt.Errorf("%w: request_id: %w", ErrInvalidRequest, err)
		}
		if strings.TrimSpace(e.RequestID) == "" {
			return Envelope{}, fmt.Errorf("%w: request_id must be a non-empty string", ErrInvalidRequest)
		}
	}
	if decodeErr != nil {
		return Envelope{RequestID: e.RequestID}, fmt.Errorf("%w: %w", ErrInvalidRequest, decodeErr)
	}
	if err := e.Validate(); err != nil {
		if e.Kind == KindCommand && errors.Is(err, errUnknownType) {
			return e, fmt.Errorf("%w: %q", ErrUnknownCommand, e.Type)
		}
		return e, fmt.Errorf("%w: %w", ErrInvalidRequest, err)
	}
	return e, nil
}

// Encode returns a JSON object without the frame delimiter.
func Encode(e Envelope) ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(e)
}
