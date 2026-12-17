package server

import (
	"errors"

	"andrewka/chat/internal/protocol"
	"andrewka/chat/internal/session"
)

// errorResponse translates only known client mistakes. The caller handles
// internal failures and decides when to close the connection.
func errorResponse(requestID string, err error) (protocol.Envelope, error) {
	switch {
	case errors.Is(err, protocol.ErrInvalidRequest):
		return protocol.InvalidRequest.New(requestID, protocol.ErrorPayload{Message: "Некорректный запрос"})
	case errors.Is(err, protocol.ErrUnknownCommand):
		return protocol.UnknownCommand.New(requestID, protocol.ErrorPayload{Message: "Неизвестная команда"})
	case errors.Is(err, session.ErrUnexpectedCommand):
		return protocol.UnexpectedCommand.New(requestID, protocol.ErrorPayload{Message: "Команда недоступна в текущем состоянии сессии"})
	case errors.Is(err, protocol.ErrInvalidPayload):
		return protocol.NewInvalidPayload(requestID, err)
	default:
		return protocol.Envelope{}, err
	}
}
