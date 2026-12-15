package protocol_test

import (
	"andrewka/chat/internal/protocol"
	"strings"
	"testing"
)

func TestRequiredPayloadFields(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload protocol.Payload
		field   string
	}{
		{"command room", protocol.SendMessagePayload{Content: "hello"}, "room_id"},
		{"command text", protocol.SendMessagePayload{RoomID: "general", Content: " \t\n"}, "content"},
		{"response ID", protocol.MessageSentPayload{MessageID: " "}, "message_id"},
		{"event ID", protocol.MessageCreatedPayload{RoomID: "general", Sender: "Alice", Content: "hello"}, "message_id"},
		{"event room", protocol.MessageCreatedPayload{MessageID: "1", Sender: "Alice", Content: "hello"}, "room_id"},
		{"event sender", protocol.MessageCreatedPayload{MessageID: "1", RoomID: "general", Sender: "\u00a0", Content: "hello"}, "sender"},
		{"event text", protocol.MessageCreatedPayload{MessageID: "1", RoomID: "general", Sender: "Alice"}, "content"},
		{"error description", protocol.ErrorPayload{Message: "\n"}, "message"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.payload.Validate(); err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("expected error naming %s, got %v", tc.field, err)
			}
		})
	}
}

func TestSendMessageValidation(t *testing.T) {
	if _, err := protocol.SendMessage.New("42", protocol.SendMessagePayload{RoomID: "general", Content: "  "}); err == nil {
		t.Fatal("accepted blank outgoing message")
	}
	env, err := protocol.Decode([]byte(`{"kind":"command","type":"send_message","request_id":"42","payload":{"room_id":"general"}}`))
	if err != nil {
		t.Fatal(err)
	}
	got, err := protocol.SendMessage.Decode(env)
	if err == nil || got != (protocol.SendMessagePayload{}) {
		t.Fatalf("expected zero value and error for missing content, got %+v, %v", got, err)
	}
}

func TestValidationPreservesWhitespace(t *testing.T) {
	checkDefinition(t, protocol.SendMessage, protocol.KindCommand, protocol.TypeSendMessage, "42", protocol.SendMessagePayload{RoomID: "general", Content: "  привет\nмир  "})
}
