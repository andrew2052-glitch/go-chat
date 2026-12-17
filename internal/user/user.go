package user

import "andrewka/chat/internal/id"

// User is identified by ID. Display names may be shared by multiple users.
type User struct {
	ID   string
	Name Name
}

// NewGuest creates a fresh identity for each guest login.
func NewGuest(rawName string) (*User, error) {
	name, err := ParseName(rawName)
	if err != nil {
		return nil, err
	}
	userID, err := id.NewPersistent()
	if err != nil {
		return nil, err
	}
	return &User{ID: userID, Name: name}, nil
}
