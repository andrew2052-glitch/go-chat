package id

import (
	"github.com/google/uuid"
	"testing"
)

func TestGenerators(t *testing.T) {
	persistent, err := NewPersistent()
	if err != nil || !IsPersistent(persistent) {
		t.Fatalf("persistent ID %q: %v", persistent, err)
	}
	session, err := NewSession()
	if err != nil {
		t.Fatal(err)
	}
	u, err := uuid.Parse(session)
	if err != nil || u.Version() != 4 || u.Variant() != uuid.RFC4122 || IsPersistent(session) || !IsSession(session) || IsSession(persistent) {
		t.Fatalf("invalid session ID %q: %v", session, err)
	}
}

func TestIsPersistentRejectsInvalidIDs(t *testing.T) {
	for _, value := range []string{
		"general",
		"01945f12-2a80-7000-0000-0123456789ab",
		"01945f12-2a80-7000-8000-0123456789AB",
		"01945f122a80700080000123456789ab",
	} {
		if IsPersistent(value) {
			t.Errorf("accepted %q", value)
		}
	}
}
