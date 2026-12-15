// Package id defines the chat's identifier formats.
package id

import "github.com/google/uuid"

// NewPersistent generates a UUIDv7 for a message, room or user.
func NewPersistent() (string, error) {
	u, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// NewSession generates a UUIDv4 for a session.
func NewSession() (string, error) {
	u, err := uuid.NewRandom()
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// IsPersistent accepts only canonical lowercase UUIDv7 strings.
func IsPersistent(value string) bool {
	u, err := uuid.Parse(value)
	return err == nil && u.Version() == 7 && u.Variant() == uuid.RFC4122 && u.String() == value
}
