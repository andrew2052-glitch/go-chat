package protocol_test

import (
	"andrewka/chat/internal/protocol"
	"testing"
	"time"
)

type comparablePayload interface {
	protocol.Payload
	comparable
}

func checkDefinition[T comparablePayload](t *testing.T, d protocol.Definition[T], kind protocol.Kind, typ protocol.Type, id string, want T) {
	t.Helper()
	env, err := d.New(id, want)
	if err != nil {
		t.Fatal(err)
	}
	if env.Kind != kind || env.Type != typ || env.RequestID != id {
		t.Fatalf("unexpected envelope: %+v", env)
	}
	data, err := protocol.Encode(env)
	if err != nil {
		t.Fatal(err)
	}
	received, err := protocol.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Decode(received)
	if err != nil || got != want {
		t.Fatalf("%s: got %+v, %v; want %+v", typ, got, err, want)
	}
}

func TestDefinitions(t *testing.T) {
	createdAt := time.Date(2025, 1, 13, 9, 50, 13, 123000000, time.UTC)
	checkDefinition(t, protocol.SendMessage, protocol.KindCommand, protocol.TypeSendMessage, "007", protocol.SendMessagePayload{RoomID: "01945f12-2a80-7000-8000-0123456789ab", Content: "Hello"})
	checkDefinition(t, protocol.MessageSent, protocol.KindResponse, protocol.TypeMessageSent, "007", protocol.MessageSentPayload{CreatedAt: createdAt, MessageID: "01945f12-2a81-7000-8000-0123456789ab"})
	checkDefinition(t, protocol.MessageCreated, protocol.KindEvent, protocol.TypeMessageCreated, "", protocol.MessageCreatedPayload{SenderID: guestID, CreatedAt: createdAt, RoomID: "01945f12-2a80-7000-8000-0123456789ab", MessageID: "01945f12-2a81-7000-8000-0123456789ab", Sender: "Alice", Content: "Hello"})
	body := protocol.ErrorPayload{Message: "error"}
	checkDefinition(t, protocol.RoomNotFound, protocol.KindError, protocol.TypeRoomNotFound, "007", body)
	checkDefinition(t, protocol.UnknownCommand, protocol.KindError, protocol.TypeUnknownCommand, "008", body)
	checkDefinition(t, protocol.UnexpectedCommand, protocol.KindError, protocol.TypeUnexpectedCommand, "009", body)
	checkDefinition(t, protocol.InvalidRequest, protocol.KindError, protocol.TypeInvalidRequest, "", body)
}

func TestDefinitionRejectsWrongType(t *testing.T) {
	env, err := protocol.RoomNotFound.New("42", protocol.ErrorPayload{Message: "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := protocol.SendMessage.Decode(env); err == nil {
		t.Fatal("decoded error as command")
	}
	if _, err := protocol.InvalidRequest.Decode(env); err == nil {
		t.Fatal("accepted different error with same payload type")
	}
}

func TestDefinitionValidation(t *testing.T) {
	createdAt := time.Date(2025, 1, 13, 9, 50, 13, 123000000, time.UTC)
	if _, err := protocol.SendMessage.New("", protocol.SendMessagePayload{RoomID: "01945f12-2a80-7000-8000-0123456789ab", Content: "hello"}); err == nil {
		t.Fatal("accepted command without request ID")
	}
	if _, err := protocol.MessageCreated.New("42", protocol.MessageCreatedPayload{SenderID: guestID, CreatedAt: createdAt, MessageID: "01945f12-2a81-7000-8000-0123456789ab", RoomID: "01945f12-2a80-7000-8000-0123456789ab", Sender: "Alice", Content: "hello"}); err == nil {
		t.Fatal("accepted event with request ID")
	}
	env := protocol.Envelope{Kind: protocol.KindResponse, Type: protocol.TypeSendMessage, RequestID: "42", Payload: []byte("{}")}
	if _, err := protocol.SendMessage.Decode(env); err == nil {
		t.Fatal("accepted wrong kind")
	}
	env.Kind = protocol.KindCommand
	env.Payload = []byte(`{"room_id":"01945f12-2a80-7000-8000-0123456789ab","content":123}`)
	got, err := protocol.SendMessage.Decode(env)
	if err == nil || got != (protocol.SendMessagePayload{}) {
		t.Fatalf("expected zero value on invalid content, got %+v, %v", got, err)
	}
}
