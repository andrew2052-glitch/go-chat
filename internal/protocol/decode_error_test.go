package protocol_test

import (
	"encoding/json"
	"errors"
	"testing"

	"andrewka/chat/internal/protocol"
)

func TestDecodeErrorCategories(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want error
		id   string
	}{
		{`{`, protocol.ErrInvalidRequest, ""},
		{`{"kind":"command","type":42,"request_id":"007","payload":{}}`, protocol.ErrInvalidRequest, "007"},
		{`{"request_id":"008","kind":[],"type":"login","payload":{}}`, protocol.ErrInvalidRequest, "008"},
		{`{"request_id":12,"kind":false,"payload":{}}`, protocol.ErrInvalidRequest, ""},
		{`{"request_id":"009","type":`, protocol.ErrInvalidRequest, ""},
		{`{"kind":"command","type":"login","request_id":"010","payload":{"name":"A` + string([]byte{0xff}) + `B"}}`, protocol.ErrInvalidRequest, ""},
		{`{"kind":"command","request_id":"007","payload":{}}`, protocol.ErrInvalidRequest, "007"},
		{`{"kind":"command","type":"missing","request_id":"007","payload":{}}`, protocol.ErrUnknownCommand, "007"},
		{`{"kind":"command","type":"missing","request_id":"007","payload":[]}`, protocol.ErrInvalidRequest, "007"},
		{`{"kind":"command","type":"missing","request_id":" ","payload":{}}`, protocol.ErrInvalidRequest, ""},
		{`{"kind":"command","type":"welcome","request_id":"007","payload":{}}`, protocol.ErrInvalidRequest, "007"},
	} {
		env, err := protocol.Decode([]byte(tc.raw))
		if !errors.Is(err, tc.want) || env.RequestID != tc.id {
			t.Errorf("%s: got %v, id %q", tc.raw, err, env.RequestID)
		}
	}
}

func TestCommandPayloadErrorOrigin(t *testing.T) {
	env := protocol.Envelope{Kind: protocol.KindCommand, Type: protocol.TypeLogin, RequestID: "007", Payload: []byte("{}")}
	_, err := protocol.Login.Decode(env)
	var field *protocol.ValidationError
	if !errors.Is(err, protocol.ErrInvalidPayload) || !errors.As(err, &field) || field.Field != "name" {
		t.Fatalf("missing field: %v", err)
	}
	env.Payload = []byte(`{"name":42}`)
	_, err = protocol.Login.Decode(env)
	var wrongType *json.UnmarshalTypeError
	if !errors.Is(err, protocol.ErrInvalidPayload) || !errors.As(err, &wrongType) {
		t.Fatalf("wrong type: %v", err)
	}
	_, err = protocol.LoginSuccess.New("007", protocol.LoginSuccessPayload{})
	if !errors.As(err, &field) || errors.Is(err, protocol.ErrInvalidPayload) {
		t.Fatalf("outgoing response: %v", err)
	}
	env.Kind, env.Type, env.Payload = protocol.KindResponse, protocol.TypeWelcome, []byte("{}")
	_, err = protocol.Welcome.Decode(env)
	if !errors.As(err, &field) || errors.Is(err, protocol.ErrInvalidPayload) {
		t.Fatalf("internal response: %v", err)
	}
}
