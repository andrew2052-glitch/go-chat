// Package broadcaster delivers messages to bounded per-session queues.
package broadcaster

import "andrewka/chat/internal/message"

type subscriber struct {
	messages   chan<- message.Msg
	disconnect func()
}

// Broadcaster is used exclusively by the owning room's event loop.
type Broadcaster struct {
	subscribers map[string]subscriber
}

func New() *Broadcaster {
	return &Broadcaster{subscribers: make(map[string]subscriber)}
}

func (b *Broadcaster) Count() int { return len(b.subscribers) }

// Register takes ownership of the queue. A duplicate ID closes only the new queue.
func (b *Broadcaster) Register(id string, messages chan<- message.Msg, disconnect func()) {
	if _, exists := b.subscribers[id]; exists {
		close(messages)
		return
	}
	b.subscribers[id] = subscriber{messages, disconnect}
}

func (b *Broadcaster) Unregister(id string) {
	if sub, ok := b.subscribers[id]; ok {
		delete(b.subscribers, id)
		close(sub.messages)
	}
}

// Send evicts a slow reader instead of blocking the other sessions.
func (b *Broadcaster) Send(id string, msg message.Msg) {
	sub, ok := b.subscribers[id]
	if !ok {
		return
	}
	select {
	case sub.messages <- msg:
	default:
		b.Unregister(id)
		sub.disconnect()
	}
}

func (b *Broadcaster) Broadcast(msg message.Msg) {
	for id := range b.subscribers {
		b.Send(id, msg)
	}
}
