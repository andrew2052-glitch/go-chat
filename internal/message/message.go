package message

import "time"

const HistorySize = 100

type Kind uint8

const (
	Chat Kind = iota
	Online
	Joined
	Left
)

// Msg holds a room event independent of its wire representation.
type Msg struct {
	Kind        Kind
	ID          string
	CreatedAt   time.Time
	From        string
	Content     string
	OnlineCount int
}
