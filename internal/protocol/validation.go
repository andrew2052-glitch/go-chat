package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"andrewka/chat/internal/id"
)

// Payload validates fields without consulting session or room state.
type Payload interface {
	Validate() error
}

// ValidationCode identifies the rule a payload field violated.
type ValidationCode string

// CodeRequired indicates a missing, empty or whitespace-only field.
const CodeRequired ValidationCode = "required"

// CodeInvalidType indicates a JSON value incompatible with the expected field type.
const CodeInvalidType ValidationCode = "invalid_type"

// CodeInvalidID indicates a non-empty ID with an incorrect format.
const CodeInvalidID ValidationCode = "invalid_id"

// CodeInvalidTime indicates a timestamp with a nonzero UTC offset.
const CodeInvalidTime ValidationCode = "invalid_time"

// CodeInvalidVersion indicates a non-positive protocol version.
const CodeInvalidVersion ValidationCode = "invalid_version"

// CodeInvalidName indicates a nonblank name rejected by user.ParseName.
const CodeInvalidName ValidationCode = "invalid_name"

func (c ValidationCode) message() string {
	switch c {
	case CodeInvalidVersion:
		return "Версия протокола должна быть положительным целым числом"
	case CodeInvalidName:
		return "Укажите имя до 32 символов без управляющих символов"
	case CodeRequired:
		return "Заполните обязательное поле"
	case CodeInvalidTime:
		return "Укажите время в UTC"
	case CodeInvalidType:
		return "Неверный тип значения поля"
	case CodeInvalidID:
		return "Ожидается UUID нужной версии в нижнем регистре с дефисами"
	default:
		return ""
	}
}

func persistentID(field, value string) error {
	if err := required(field, value); err != nil {
		return err
	}
	if !id.IsPersistent(value) {
		return &ValidationError{Field: field, Code: CodeInvalidID}
	}
	return nil
}

// ValidationError identifies a field by its JSON name and the failed rule.
type ValidationError struct {
	Field string
	Code  ValidationCode
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validation failed for field %q: %s", e.Field, e.Code)
}

func required(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return &ValidationError{Field: field, Code: CodeRequired}
	}
	return nil
}

// NewInvalidPayload builds a client response from a command validation failure.
// It returns unrelated errors unchanged so the caller can handle them separately.
func NewInvalidPayload(requestID string, err error) (Envelope, error) {
	if err == nil {
		return Envelope{}, errors.New("expected a validation error")
	}
	var failure *ValidationError
	if !errors.As(err, &failure) || failure == nil {
		var mismatch *json.UnmarshalTypeError
		if !errors.Is(err, ErrInvalidPayload) || !errors.As(err, &mismatch) || mismatch == nil {
			return Envelope{}, err
		}
		field := mismatch.Field
		if field == "" {
			field = "payload"
		}
		failure = &ValidationError{Field: field, Code: CodeInvalidType}
	}
	return InvalidPayload.New(requestID, ValidationErrorPayload{
		Field:   failure.Field,
		Code:    failure.Code,
		Message: failure.Code.message(),
	})
}
