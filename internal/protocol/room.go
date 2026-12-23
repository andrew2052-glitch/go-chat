package protocol

type RoomInfoPayload struct {
	RoomID string `json:"room_id"`
	Online int    `json:"online"`
}

func (p RoomInfoPayload) Validate() error {
	if err := persistentID("room_id", p.RoomID); err != nil {
		return err
	}
	if p.Online < 1 {
		return &ValidationError{Field: "online", Code: CodeRequired}
	}
	return nil
}

type PresencePayload struct {
	UserID string `json:"user_id"`
	RoomID string `json:"room_id"`
	Name   string `json:"name"`
}

func (p PresencePayload) Validate() error {
	if err := persistentID("room_id", p.RoomID); err != nil {
		return err
	}
	if err := persistentID("user_id", p.UserID); err != nil {
		return err
	}
	return validateName(p.Name)
}
