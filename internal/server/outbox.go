package server

import (
	"context"
	"sync"
)

// One connection owns the queue. Multiple producers may enqueue messages,
// but only the writer calls write.
type outbox struct {
	mu     sync.Mutex
	closed bool
	queue  chan []byte
}

func newOutbox(capacity int) *outbox {
	return &outbox{queue: make(chan []byte, capacity)}
}

// TrySend never waits for space. A full or closed queue rejects the message.
// The queue shares the backing array. Producers and writers must treat it as read-only.
func (o *outbox) TrySend(msg []byte) bool {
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
func (o *outbox) writeLoop(ctx context.Context, write func([]byte) error) error {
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
