package protocol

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
	if err := required("room_id", p.RoomID); err != nil {
		return err
	}
	return required("content", p.Content)
}

func (p MessageSentPayload) Validate() error {
	return required("message_id", p.MessageID)
}

func (p MessageCreatedPayload) Validate() error {
	if err := required("message_id", p.MessageID); err != nil {
		return err
	}
	if err := required("room_id", p.RoomID); err != nil {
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
