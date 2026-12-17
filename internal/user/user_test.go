package user_test

import (
	"testing"

	"andrewka/chat/internal/id"
	"andrewka/chat/internal/user"
)

func TestGuestsMayShareDisplayName(t *testing.T) {
	first, err := user.NewGuest("  Анна  ")
	if err != nil {
		t.Fatal(err)
	}
	second, err := user.NewGuest("Анна")
	if err != nil {
		t.Fatal(err)
	}
	if first.Name != "Анна" || second.Name != first.Name {
		t.Fatalf("unexpected names %q and %q", first.Name, second.Name)
	}
	if !id.IsPersistent(first.ID) || !id.IsPersistent(second.ID) || first.ID == second.ID {
		t.Fatalf("expected distinct UUIDv7s, got %q and %q", first.ID, second.ID)
	}
}

func TestNewGuestRejectsInvalidName(t *testing.T) {
	if guest, err := user.NewGuest(" \t "); err == nil || guest != nil {
		t.Fatalf("expected no guest and a validation error, got %+v, %v", guest, err)
	}
}
