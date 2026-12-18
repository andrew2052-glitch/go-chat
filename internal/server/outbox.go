package server

import (
	"context"
	"sync"
)

// One connection owns the queue. Multiple producers may enqueue messages,
// but only the writer calls write.
type outbox struct {
	mu       sync.Mutex
	closed   bool
	queue    chan []byte
	done     chan struct{}
	writeErr error // Published by closing done.
}

func newOutbox(capacity int) *outbox {
	return &outbox{queue: make(chan []byte, capacity), done: make(chan struct{})}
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

// Done closes when the single writer exits, including on failure.
func (o *outbox) Done() <-chan struct{} { return o.done }

// Wait returns the same write result to every waiter.
func (o *outbox) Wait() error {
	<-o.done
	return o.writeErr
}

// Start writeLoop exactly once. Canceling ctx aborts the drain. The connection owner interrupts pending I/O.
func (o *outbox) writeLoop(ctx context.Context, write func([]byte) error) (err error) {
	defer func() {
		o.close()
		o.writeErr = err
		close(o.done)
	}()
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
