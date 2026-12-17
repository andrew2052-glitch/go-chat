package protocol

import "errors"

// These markers identify failures while decoding input. Building an outgoing
// message with Definition.New never adds them.
var (
	ErrInvalidRequest = errors.New("invalid request")
	ErrUnknownCommand = errors.New("unknown command")
	ErrInvalidPayload = errors.New("invalid command payload")
)
