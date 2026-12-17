package protocol

import (
	"andrewka/chat/internal/id"
	"andrewka/chat/internal/user"
)

type LoginPayload struct {
	Name string `json:"name"`
}

type LoginSuccessPayload struct {
	UserID    string `json:"user_id"`
	SessionID string `json:"session_id"`
	Name      string `json:"name"`
}

func validateName(name string) error {
	if err := required("name", name); err != nil {
		return err
	}
	if _, err := user.ParseName(name); err != nil {
		return &ValidationError{Field: "name", Code: CodeInvalidName}
	}
	return nil
}

func (p LoginPayload) Validate() error {
	return validateName(p.Name)
}

func (p LoginSuccessPayload) Validate() error {
	if err := persistentID("user_id", p.UserID); err != nil {
		return err
	}
	if err := required("session_id", p.SessionID); err != nil {
		return err
	}
	if !id.IsSession(p.SessionID) {
		return &ValidationError{Field: "session_id", Code: CodeInvalidID}
	}
	return validateName(p.Name)
}
