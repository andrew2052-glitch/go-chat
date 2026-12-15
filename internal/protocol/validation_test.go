package protocol_test

import (
	"andrewka/chat/internal/protocol"
	"bytes"
	"errors"
	"fmt"
	"testing"
)

func TestNewInvalidPayload(t *testing.T) {
	cmd, err := protocol.Decode([]byte(`{"kind":"command","type":"send_message","request_id":"007","payload":{"room_id":"01945f12-2a80-7000-8000-0123456789ab"}}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = protocol.SendMessage.Decode(cmd)
	if err == nil {
		t.Fatal("missing content accepted")
	}
	reply, err := protocol.NewInvalidPayload(cmd.RequestID, fmt.Errorf("private context: %w", err))
	if err != nil {
		t.Fatal(err)
	}
	data, err := protocol.Encode(reply)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("private context")) {
		t.Fatal("internal error leaked")
	}
	env, err := protocol.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if env.Kind != protocol.KindError || env.Type != "invalid_payload" || env.RequestID != "007" {
		t.Fatalf("unexpected envelope: %+v", env)
	}
	payload, err := protocol.InvalidPayload.Decode(env)
	if err != nil || payload.Field != "content" || payload.Code != protocol.CodeRequired || payload.Message == "" {
		t.Fatalf("unexpected payload: %+v, %v", payload, err)
	}
}

func TestInvalidPayloadFields(t *testing.T) {
	for _, raw := range []string{
		`{"message":"missing"}`,
		`{"field":" ","code":"required","message":"missing"}`,
		`{"field":"content","message":"missing"}`,
		`{"field":"content","code":"unknown","message":"missing"}`,
		`{"field":"content","code":"required"}`,
	} {
		env := protocol.Envelope{Kind: protocol.KindError, Type: protocol.TypeInvalidPayload, Payload: []byte(raw)}
		if _, err := protocol.InvalidPayload.Decode(env); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestNewInvalidPayloadRejectsUnrelatedErrors(t *testing.T) {
	other := errors.New("unrelated")
	if _, err := protocol.NewInvalidPayload("42", other); err != other {
		t.Fatalf("got %v, want original error", err)
	}
	if _, err := protocol.NewInvalidPayload("42", nil); err == nil {
		t.Fatal("accepted nil error")
	}
}

func TestInvalidID(t *testing.T) {
	cmd, err := protocol.Decode([]byte(`{"kind":"command","type":"send_message","request_id":"client-007","payload":{"room_id":"general","content":"hello"}}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = protocol.SendMessage.Decode(cmd)
	reply, err := protocol.NewInvalidPayload(cmd.RequestID, err)
	if err != nil {
		t.Fatal(err)
	}
	body, err := protocol.InvalidPayload.Decode(reply)
	if err != nil || reply.RequestID != "client-007" || body.Field != "room_id" || body.Code != protocol.CodeInvalidID {
		t.Fatalf("unexpected reply %+v: %v", reply, err)
	}
	_, err = protocol.MessageSent.New("007", protocol.MessageSentPayload{MessageID: "123"})
	var failure *protocol.ValidationError
	if !errors.As(err, &failure) || failure.Field != "message_id" || failure.Code != protocol.CodeInvalidID {
		t.Fatalf("unexpected message ID error: %v", err)
	}
}
