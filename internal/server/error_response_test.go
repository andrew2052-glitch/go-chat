package server

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"andrewka/chat/internal/protocol"
	"andrewka/chat/internal/session"
)

func TestErrorResponse(t *testing.T) {
	s, err := session.New()
	if err != nil {
		t.Fatal(err)
	}
	// Each step runs on the same connection, including retries.
	for _, tc := range []struct {
		name, raw, id string
		want          protocol.Type
		code          protocol.ValidationCode
	}{
		{"broken JSON", `{`, "", protocol.TypeInvalidRequest, ""},
		{"invalid envelope", `{"kind":"command","request_id":"001","payload":{}}`, "001", protocol.TypeInvalidRequest, ""},
		{"unknown", `{"kind":"command","type":"missing","request_id":"002","payload":{}}`, "002", protocol.TypeUnknownCommand, ""},
		{"early login", `{"kind":"command","type":"login","request_id":"003","payload":{"name":"Ann"}}`, "003", protocol.TypeUnexpectedCommand, ""},
		{"hello", `{"kind":"command","type":"hello","request_id":"004","payload":{"supported_versions":[1]}}`, "004", protocol.TypeWelcome, ""},
		{"wrong type", `{"kind":"command","type":"login","request_id":"005","payload":{"name":42}}`, "005", protocol.TypeInvalidPayload, protocol.CodeInvalidType},
		{"invalid name", `{"kind":"command","type":"login","request_id":"006","payload":{"name":"A\tB"}}`, "006", protocol.TypeInvalidPayload, protocol.CodeInvalidName},
		{"retry", `{"kind":"command","type":"login","request_id":"007","payload":{"name":"Ann"}}`, "007", protocol.TypeLoginSuccess, ""},
	} {
		cmd, err := protocol.Decode([]byte(tc.raw))
		var reply protocol.Envelope
		if err == nil {
			reply, err = s.Handle(cmd)
		}
		if err != nil {
			reply, err = errorResponse(cmd.RequestID, fmt.Errorf("private context: %w", err))
		}
		if err != nil || reply.Type != tc.want || reply.RequestID != tc.id {
			t.Fatalf("%s: %+v, %v", tc.name, reply, err)
		}
		data, err := protocol.Encode(reply)
		if err != nil || bytes.Contains(data, []byte("private context")) {
			t.Fatalf("%s: %s, %v", tc.name, data, err)
		}
		if tc.code != "" {
			body, err := protocol.InvalidPayload.Decode(reply)
			if err != nil || body.Field != "name" || body.Code != tc.code {
				t.Fatalf("%s: %+v, %v", tc.name, body, err)
			}
		}
	}
}

func TestErrorResponsePreservesInternalErrors(t *testing.T) {
	_, outgoing := protocol.LoginSuccess.New("007", protocol.LoginSuccessPayload{})
	for _, cause := range []error{outgoing, session.ErrSessionClosed, errors.New("private failure")} {
		reply, err := errorResponse("007", cause)
		if err != cause || reply.Type != "" || reply.Payload != nil {
			t.Fatalf("expected original error %v and no reply, got %+v, %v", cause, reply, err)
		}
	}
}
