package protocol_test

import (
	"errors"
	"strings"
	"testing"

	"andrewka/chat/internal/protocol"
)

const (
	guestID   = "01945f12-2a80-7000-8000-0123456789ab"
	sessionID = "f47ac10b-58cc-4372-a567-0e02b2c3d479"
)

func TestLoginRoundTrip(t *testing.T) {
	checkDefinition(t, protocol.Login, protocol.KindCommand, protocol.TypeLogin, "002", protocol.LoginPayload{Name: " Анна "})
	checkDefinition(t, protocol.LoginSuccess, protocol.KindResponse, protocol.TypeLoginSuccess, "002", protocol.LoginSuccessPayload{UserID: guestID, SessionID: sessionID, Name: "Анна"})
}

func TestLoginValidation(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		field string
		code  protocol.ValidationCode
	}{
		{`{}`, "name", protocol.CodeRequired},
		{`{"name":"  "}`, "name", protocol.CodeRequired},
		{`{"name":"A\tB"}`, "name", protocol.CodeInvalidName},
		{`{"name":"` + strings.Repeat("Я", 33) + `"}`, "name", protocol.CodeInvalidName},
	} {
		_, err := protocol.Login.Decode(protocol.Envelope{Kind: protocol.KindCommand, Type: protocol.TypeLogin, RequestID: "002", Payload: []byte(tc.raw)})
		var failure *protocol.ValidationError
		if !errors.As(err, &failure) || failure.Field != tc.field || failure.Code != tc.code {
			t.Errorf("%s: %v", tc.raw, err)
		}
	}
}

func TestLoginSuccessValidation(t *testing.T) {
	for _, tc := range []struct {
		userID, sessionID, name, field string
		code                           protocol.ValidationCode
	}{
		{"", sessionID, "Ann", "user_id", protocol.CodeRequired},
		{guestID, "", "Ann", "session_id", protocol.CodeRequired},
		{guestID, sessionID, "", "name", protocol.CodeRequired},
		{sessionID, sessionID, "Ann", "user_id", protocol.CodeInvalidID},
		{guestID, guestID, "Ann", "session_id", protocol.CodeInvalidID},
		{guestID, strings.ToUpper(sessionID), "Ann", "session_id", protocol.CodeInvalidID},
	} {
		_, err := protocol.LoginSuccess.New("002", protocol.LoginSuccessPayload{UserID: tc.userID, SessionID: tc.sessionID, Name: tc.name})
		var failure *protocol.ValidationError
		if !errors.As(err, &failure) || failure.Field != tc.field || failure.Code != tc.code {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}
