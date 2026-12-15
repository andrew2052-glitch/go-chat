package protocol_test

import (
	"andrewka/chat/internal/protocol"
	"errors"
	"testing"
)

func checkRequiredError(t *testing.T, err error, field string) {
	t.Helper()
	var got *protocol.ValidationError
	if !errors.As(err, &got) {
		t.Fatalf("expected *protocol.ValidationError, got %v", err)
	}
	if got.Field != field || got.Code != protocol.CodeRequired {
		t.Fatalf("expected required field %q, got %+v", field, got)
	}
}

func TestRequiredPayloadFields(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload protocol.Payload
		field   string
	}{
		{"command room", protocol.SendMessagePayload{Content: "hello"}, "room_id"},
		{"command text", protocol.SendMessagePayload{RoomID: "01945f12-2a80-7000-8000-0123456789ab", Content: " \t\n"}, "content"},
		{"response ID", protocol.MessageSentPayload{MessageID: " "}, "message_id"},
		{"event ID", protocol.MessageCreatedPayload{RoomID: "01945f12-2a80-7000-8000-0123456789ab", Sender: "Alice", Content: "hello"}, "message_id"},
		{"event room", protocol.MessageCreatedPayload{MessageID: "01945f12-2a81-7000-8000-0123456789ab", Sender: "Alice", Content: "hello"}, "room_id"},
		{"event sender", protocol.MessageCreatedPayload{MessageID: "01945f12-2a81-7000-8000-0123456789ab", RoomID: "01945f12-2a80-7000-8000-0123456789ab", Sender: "\u00a0", Content: "hello"}, "sender"},
		{"event text", protocol.MessageCreatedPayload{MessageID: "01945f12-2a81-7000-8000-0123456789ab", RoomID: "01945f12-2a80-7000-8000-0123456789ab", Sender: "Alice"}, "content"},
		{"error description", protocol.ErrorPayload{Message: "\n"}, "message"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkRequiredError(t, tc.payload.Validate(), tc.field)
		})
	}
}

func TestSendMessageValidation(t *testing.T) {
	_, err := protocol.SendMessage.New("42", protocol.SendMessagePayload{RoomID: "01945f12-2a80-7000-8000-0123456789ab", Content: "  "})
	checkRequiredError(t, err, "content")
	env, err := protocol.Decode([]byte(`{"kind":"command","type":"send_message","request_id":"42","payload":{"room_id":"01945f12-2a80-7000-8000-0123456789ab"}}`))
	if err != nil {
		t.Fatal(err)
	}
	got, err := protocol.SendMessage.Decode(env)
	checkRequiredError(t, err, "content")
	if got != (protocol.SendMessagePayload{}) {
		t.Fatalf("expected zero value and error for missing content, got %+v, %v", got, err)
	}
}

func TestValidationPreservesWhitespace(t *testing.T) {
	checkDefinition(t, protocol.SendMessage, protocol.KindCommand, protocol.TypeSendMessage, "42", protocol.SendMessagePayload{RoomID: "01945f12-2a80-7000-8000-0123456789ab", Content: "  привет\nмир  "})
}
