package session

// State describes the current phase of a connection.
type State uint8

const (
	StateConnected State = iota
	StateNegotiated
	StateAuthenticated
	StateClosed
)
