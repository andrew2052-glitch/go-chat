package broadcaster

import (
	"testing"

	"andrewka/chat/internal/message"
)

func TestSlowSubscriberOnlyLosesItsOwnQueue(t *testing.T) {
	b := New()
	slow, fast := make(chan message.Msg, 1), make(chan message.Msg, 2)
	sender := func(q chan message.Msg) func(message.Msg) bool {
		return func(m message.Msg) bool {
			select {
			case q <- m:
				return true
			default:
				return false
			}
		}
	}
	disconnected := 0
	b.Register("slow", sender(slow), func() { disconnected++ })
	b.Register("fast", sender(fast), func() { t.Fatal("fast reader disconnected") })
	b.Broadcast(message.Msg{Content: "first"})
	b.Broadcast(message.Msg{Content: "second"})
	b.Unregister("slow")
	if disconnected != 1 || b.Count() != 1 {
		t.Fatalf("disconnects=%d, subscribers=%d", disconnected, b.Count())
	}
	if (<-slow).Content != "first" {
		t.Fatal("missing queued message")
	}
	if !sender(slow)(message.Msg{}) {
		t.Fatal("owner cannot reuse queue")
	}
	if (<-fast).Content != "first" || (<-fast).Content != "second" {
		t.Fatal("delivery order changed")
	}
}
