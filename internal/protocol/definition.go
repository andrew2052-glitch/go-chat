package protocol

import (
	"encoding/json"
	"fmt"
)

// Definition binds a wire message type to its Go payload type.
type Definition[T Payload] struct {
	typ Type
}

var (
	RoomInfo           = Definition[RoomInfoPayload]{typ: TypeRoomInfo}
	UserJoined         = Definition[PresencePayload]{typ: TypeUserJoined}
	UserLeft           = Definition[PresencePayload]{typ: TypeUserLeft}
	Hello              = Definition[HelloPayload]{typ: TypeHello}
	Welcome            = Definition[WelcomePayload]{typ: TypeWelcome}
	Login              = Definition[LoginPayload]{typ: TypeLogin}
	LoginSuccess       = Definition[LoginSuccessPayload]{typ: TypeLoginSuccess}
	UnsupportedVersion = Definition[UnsupportedVersionPayload]{typ: TypeUnsupportedVersion}
	SendMessage        = Definition[SendMessagePayload]{typ: TypeSendMessage}
	MessageSent        = Definition[MessageSentPayload]{typ: TypeMessageSent}
	MessageCreated     = Definition[MessageCreatedPayload]{typ: TypeMessageCreated}
	RoomNotFound       = Definition[ErrorPayload]{typ: TypeRoomNotFound}
	InvalidRequest     = Definition[ErrorPayload]{typ: TypeInvalidRequest}
	InvalidPayload     = Definition[ValidationErrorPayload]{typ: TypeInvalidPayload}
	UnknownCommand     = Definition[ErrorPayload]{typ: TypeUnknownCommand}
	UnexpectedCommand  = Definition[ErrorPayload]{typ: TypeUnexpectedCommand}
)

func (t Type) kind() Kind {
	switch t {
	case TypeHello, TypeLogin, TypeSendMessage:
		return KindCommand
	case TypeWelcome, TypeLoginSuccess, TypeMessageSent:
		return KindResponse
	case TypeRoomInfo, TypeUserJoined, TypeUserLeft, TypeMessageCreated:
		return KindEvent
	case TypeUnsupportedVersion, TypeRoomNotFound, TypeInvalidRequest, TypeInvalidPayload,
		TypeUnknownCommand, TypeUnexpectedCommand:
		return KindError
	default:
		return ""
	}
}

// New builds a validated envelope. Pass an empty request ID for events.
func (d Definition[T]) New(requestID string, payload T) (Envelope, error) {
	if err := payload.Validate(); err != nil {
		return Envelope{}, fmt.Errorf("validate %q payload: %w", d.typ, err)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, err
	}
	env := Envelope{
		Kind:      d.typ.kind(),
		Type:      d.typ,
		RequestID: requestID,
		Payload:   data,
	}
	if err := env.Validate(); err != nil {
		return Envelope{}, err
	}
	return env, nil
}

// Decode checks the envelope before decoding its payload into T.
func (d Definition[T]) Decode(env Envelope) (T, error) {
	var zero T
	if env.Type != d.typ {
		return zero, fmt.Errorf("expected message type %q, got %q", d.typ, env.Type)
	}
	if err := env.Validate(); err != nil {
		return zero, err
	}
	var payload T
	if err := json.Unmarshal(env.Payload, &payload); err != nil {
		return zero, d.payloadError(err)
	}
	if err := payload.Validate(); err != nil {
		return zero, d.payloadError(err)
	}
	return payload, nil
}

// Only command payloads originate from the client. A failure decoding a
// server-generated reply must not be reported as a client mistake.
func (d Definition[T]) payloadError(err error) error {
	if d.typ.kind() == KindCommand {
		return fmt.Errorf("%w: %q: %w", ErrInvalidPayload, d.typ, err)
	}
	return fmt.Errorf("decode %q payload: %w", d.typ, err)
}
