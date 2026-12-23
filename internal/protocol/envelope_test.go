package protocol

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

func TestEnvelopeRoundTrip(t *testing.T) {
	createdAt := time.Date(2025, 1, 13, 9, 50, 13, 123000000, time.UTC)
	for _, tc := range []struct {
		kind    Kind
		typ     Type
		id      string
		payload any
	}{
		{KindCommand, TypeSendMessage, "42", SendMessagePayload{RoomID: "01945f12-2a80-7000-8000-0123456789ab", Content: "Привет!\nКак дела?"}},
		{KindResponse, TypeMessageSent, "42", MessageSentPayload{CreatedAt: createdAt, MessageID: "01945f12-2a81-7000-8000-0123456789ab"}},
		{KindEvent, TypeMessageCreated, "", MessageCreatedPayload{SenderID: "01945f12-2a83-7000-8000-0123456789ab", CreatedAt: createdAt, MessageID: "01945f12-2a81-7000-8000-0123456789ab", RoomID: "01945f12-2a80-7000-8000-0123456789ab", Sender: "Alice", Content: "Hello"}},
		{KindError, TypeRoomNotFound, "42", ErrorPayload{Message: "Комната не существует"}},
		{KindError, TypeInvalidRequest, "", ErrorPayload{Message: "Некорректный запрос"}},
	} {
		t.Run(string(tc.typ), func(t *testing.T) {
			payload, err := json.Marshal(tc.payload)
			if err != nil {
				t.Fatal(err)
			}
			data, err := Encode(Envelope{Kind: tc.kind, Type: tc.typ, RequestID: tc.id, Payload: payload})
			if err != nil {
				t.Fatal(err)
			}
			if bytes.ContainsAny(data, "\r\n") || bytes.Contains(data, []byte(`"request_id"`)) != (tc.id != "") {
				t.Fatalf("unexpected wire data: %s", data)
			}
			got, err := Decode(data)
			if err != nil || got.Kind != tc.kind || got.Type != tc.typ || got.RequestID != tc.id || !bytes.Equal(got.Payload, payload) {
				t.Fatalf("decoded %+v, %v", got, err)
			}
		})
	}
}

func TestDecodeCommand(t *testing.T) {
	data := []byte(`{"kind":"command","type":"send_message","request_id":"007","payload":{"room_id":"01945f12-2a80-7000-8000-0123456789ab","content":"Hello"}}`)
	cmd, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data) // The framer may reuse its buffer on the next read.
	var body SendMessagePayload
	if err := json.Unmarshal(cmd.Payload, &body); err != nil {
		t.Fatal(err)
	}
	if cmd.RequestID != "007" || body.RoomID != "01945f12-2a80-7000-8000-0123456789ab" || body.Content != "Hello" {
		t.Fatalf("got %+v, %+v", cmd, body)
	}
}

func TestUnknownCommandPreservesID(t *testing.T) {
	cmd, err := Decode([]byte(`{"kind":"command","type":"unexpected","request_id":"42","payload":{}}`))
	if err == nil || cmd.RequestID != "42" {
		t.Fatalf("got %+v, %v", cmd, err)
	}
}

func TestInvalidEnvelope(t *testing.T) {
	for _, s := range []string{
		`{`,
		`{"kind":"unknown","type":"send_message","request_id":"1","payload":{}}`,
		`{"kind":"command","request_id":"1","payload":{}}`,
		`{"kind":"event","type":"send_message","payload":{}}`,
		`{"kind":"command","type":"send_message","payload":{}}`,
		`{"kind":"response","type":"message_sent","payload":{}}`,
		`{"kind":"response","type":"message_sent","request_id":"  ","payload":{}}`,
		`{"kind":"event","type":"message_created","request_id":"1","payload":{}}`,
		`{"kind":"event","type":"message_created","request_id":null,"payload":{}}`,
		`{"kind":"error","type":"invalid_request","request_id":"","payload":{}}`,
		`{"kind":"error","type":"invalid_request","request_id":1,"payload":{}}`,
		`{"kind":"error","type":"invalid_request"}`,
		`{"kind":"error","type":"invalid_request","payload":null}`,
		`{"kind":"error","type":"invalid_request","payload":[]}`,
	} {
		if _, err := Decode([]byte(s)); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
	if _, err := Encode(Envelope{Kind: KindResponse, Type: TypeMessageSent, Payload: json.RawMessage("{}")}); err == nil {
		t.Error("encoded response without request_id")
	}
}
