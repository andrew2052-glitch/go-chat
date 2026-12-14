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
