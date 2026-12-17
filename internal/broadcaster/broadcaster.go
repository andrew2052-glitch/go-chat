// Package broadcaster delivers messages to bounded per-session queues.
package broadcaster

import "andrewka/chat/internal/message"

type subscriber struct {
	trySend    func(message.Msg) bool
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

// Register borrows a non-blocking sender. Only its owner closes the queue.
func (b *Broadcaster) Register(id string, trySend func(message.Msg) bool, disconnect func()) {
	if _, exists := b.subscribers[id]; exists {
		return
	}
	b.subscribers[id] = subscriber{trySend, disconnect}
}

func (b *Broadcaster) Unregister(id string) {
	delete(b.subscribers, id)
}

// Send evicts a slow reader instead of blocking the other sessions.
func (b *Broadcaster) Send(id string, msg message.Msg) {
	sub, ok := b.subscribers[id]
	if !ok {
		return
	}
	if !sub.trySend(msg) {
		b.Unregister(id)
		sub.disconnect()
	}
}

func (b *Broadcaster) Broadcast(msg message.Msg) {
	for id := range b.subscribers {
		b.Send(id, msg)
	}
}
