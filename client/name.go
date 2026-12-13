package client

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxNameRunes = 32

// Name is a client's display name. Use ParseName for user input.
type Name string

// ParseName trims surrounding whitespace and validates the remaining name.
func ParseName(raw string) (Name, error) {
	name := strings.TrimSpace(raw)
	switch {
	case name == "":
		return "", errors.New("имя не может быть пустым")
	case !utf8.ValidString(name):
		return "", errors.New("некорректная кодировка имени")
	case utf8.RuneCountInString(name) > maxNameRunes:
		return "", errors.New("слишком длинное имя")
	case strings.IndexFunc(name, unicode.IsControl) >= 0:
		return "", errors.New("имя содержит управляющие символы")
	}
	return Name(name), nil
}
