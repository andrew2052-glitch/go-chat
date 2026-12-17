package server

import (
	"context"
	"sync"

	"andrewka/chat/internal/message"
)

// Allow a full history, live traffic, the greeting and the online count.
const outboxCapacity = 2*message.HistorySize + 2

// One connection owns the queue. Multiple producers may enqueue messages,
// but only the writer calls write.
type outbox struct {
	mu     sync.Mutex
	closed bool
	queue  chan message.Msg
}

func newOutbox(capacity int) *outbox {
	return &outbox{queue: make(chan message.Msg, capacity)}
}

// TrySend never waits for space. A full or closed queue rejects the message.
func (o *outbox) TrySend(msg message.Msg) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return false
	}
	select {
	case o.queue <- msg:
		return true
	default:
		return false
	}
}

// close stops admission and lets the writer drain accepted messages.
func (o *outbox) close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.closed {
		o.closed = true
		close(o.queue)
	}
}

// Canceling ctx aborts the drain. The connection owner interrupts pending I/O.
func (o *outbox) writeLoop(ctx context.Context, write func(message.Msg) error) error {
	defer o.close()
	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-o.queue:
			if !ok || ctx.Err() != nil {
				return nil
			}
			if err := write(msg); err != nil {
				return err
			}
		}
	}
}
