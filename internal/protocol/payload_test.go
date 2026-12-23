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
		{"event ID", protocol.MessageCreatedPayload{SenderID: guestID, RoomID: "01945f12-2a80-7000-8000-0123456789ab", Sender: "Alice", Content: "hello"}, "message_id"},
		{"event room", protocol.MessageCreatedPayload{SenderID: guestID, MessageID: "01945f12-2a81-7000-8000-0123456789ab", Sender: "Alice", Content: "hello"}, "room_id"},
		{"event sender", protocol.MessageCreatedPayload{SenderID: guestID, MessageID: "01945f12-2a81-7000-8000-0123456789ab", RoomID: "01945f12-2a80-7000-8000-0123456789ab", Sender: "\u00a0", Content: "hello"}, "sender"},
		{"event text", protocol.MessageCreatedPayload{SenderID: guestID, MessageID: "01945f12-2a81-7000-8000-0123456789ab", RoomID: "01945f12-2a80-7000-8000-0123456789ab", Sender: "Alice"}, "content"},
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

func TestCreatedAt(t *testing.T) {
	const messageID = "01945f12-2a81-7000-8000-0123456789ab"
	_, err := protocol.MessageSent.New("007", protocol.MessageSentPayload{MessageID: messageID})
	checkRequiredError(t, err, "created_at")
	_, err = protocol.MessageCreated.New("", protocol.MessageCreatedPayload{SenderID: guestID,
		MessageID: messageID, RoomID: "01945f12-2a80-7000-8000-0123456789ab", Sender: "Alice", Content: "hello",
	})
	checkRequiredError(t, err, "created_at")

	for _, suffix := range []string{"", `,"created_at":null`, `,"created_at":"0001-01-01T00:00:00Z"`} {
		env := protocol.Envelope{Kind: protocol.KindResponse, Type: protocol.TypeMessageSent, RequestID: "007", Payload: []byte(`{"message_id":"` + messageID + `"` + suffix + "}")}
		_, err := protocol.MessageSent.Decode(env)
		checkRequiredError(t, err, "created_at")
	}
	env := protocol.Envelope{Kind: protocol.KindEvent, Type: protocol.TypeMessageCreated, Payload: []byte(`{"message_id":"01945f12-2a81-7000-8000-0123456789ab","room_id":"01945f12-2a80-7000-8000-0123456789ab","sender_id":"01945f12-2a83-7000-8000-0123456789ab","sender":"Alice","content":"hello","created_at":"2025-01-13T12:50:13+03:00"}`)}
	_, err = protocol.MessageCreated.Decode(env)
	var failure *protocol.ValidationError
	if !errors.As(err, &failure) || failure.Field != "created_at" || failure.Code != protocol.CodeInvalidTime {
		t.Fatalf("unexpected offset error: %v", err)
	}
}

func TestEventUserIDs(t *testing.T) {
	const room = "01945f12-2a80-7000-8000-0123456789ab"
	for _, id := range []string{"", sessionID} {
		for _, tc := range []struct {
			field   string
			payload protocol.Payload
		}{
			{"user_id", protocol.PresencePayload{RoomID: room, UserID: id, Name: "Alice"}},
			{"sender_id", protocol.MessageCreatedPayload{RoomID: room, MessageID: guestID, SenderID: id, Sender: "Alice", Content: "hello"}},
		} {
			err := tc.payload.Validate()
			if id == "" {
				checkRequiredError(t, err, tc.field)
				continue
			}
			var got *protocol.ValidationError
			if !errors.As(err, &got) || got.Field != tc.field || got.Code != protocol.CodeInvalidID {
				t.Errorf("expected invalid UUID for %s, got %v", tc.field, err)
			}
		}
	}
}
