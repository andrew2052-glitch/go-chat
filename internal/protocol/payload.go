package protocol

import "fmt"

type SendMessagePayload struct {
	RoomID  string `json:"room_id"`
	Content string `json:"content"`
}

type MessageSentPayload struct {
	MessageID string `json:"message_id"`
}

type MessageCreatedPayload struct {
	MessageID string `json:"message_id"`
	RoomID    string `json:"room_id"`
	Sender    string `json:"sender"`
	Content   string `json:"content"`
}

type ErrorPayload struct {
	Message string `json:"message"`
}

func (p SendMessagePayload) Validate() error {
	if err := persistentID("room_id", p.RoomID); err != nil {
		return err
	}
	return required("content", p.Content)
}

func (p MessageSentPayload) Validate() error {
	return persistentID("message_id", p.MessageID)
}

func (p MessageCreatedPayload) Validate() error {
	if err := persistentID("message_id", p.MessageID); err != nil {
		return err
	}
	if err := persistentID("room_id", p.RoomID); err != nil {
		return err
	}
	if err := required("sender", p.Sender); err != nil {
		return err
	}
	return required("content", p.Content)
}

func (p ErrorPayload) Validate() error {
	return required("message", p.Message)
}

type ValidationErrorPayload struct {
	Field   string         `json:"field"`
	Code    ValidationCode `json:"code"`
	Message string         `json:"message"`
}

func (p ValidationErrorPayload) Validate() error {
	if err := required("field", p.Field); err != nil {
		return err
	}
	if err := required("code", string(p.Code)); err != nil {
		return err
	}
	if p.Code.message() == "" {
		return fmt.Errorf("unknown validation code %q", p.Code)
	}
	return required("message", p.Message)
}
