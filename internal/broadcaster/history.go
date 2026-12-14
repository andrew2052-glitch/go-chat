package broadcaster

import (
	"andrewka/chat/internal/message"
	"iter"
)

type history struct {
	messages [message.HistorySize]message.Msg
	first    int
	size     int
}

func (h *history) add(msg message.Msg) {
	h.messages[(h.first+h.size)%len(h.messages)] = msg
	if h.size < len(h.messages) {
		h.size++
	} else {
		h.first = (h.first + 1) % len(h.messages)
	}
}

// all yields retained messages from oldest to newest.
func (h *history) all() iter.Seq[message.Msg] {
	return func(yield func(message.Msg) bool) {
		for i := 0; i < h.size; i++ {
			if !yield(h.messages[(h.first+i)%len(h.messages)]) {
				return
			}
		}
	}
}
