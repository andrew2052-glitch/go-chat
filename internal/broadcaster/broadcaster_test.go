package broadcaster

import (
	"testing"

	"andrewka/chat/internal/message"
)

func TestSlowSubscriberOnlyLosesItsOwnQueue(t *testing.T) {
	b := New()
	slow, fast := make(chan message.Msg, 1), make(chan message.Msg, 2)
	disconnected := 0
	b.Register("slow", slow, func() { disconnected++ })
	b.Register("fast", fast, func() { t.Fatal("fast reader disconnected") })
	b.Broadcast(message.Msg{Content: "first"})
	b.Broadcast(message.Msg{Content: "second"})
	b.Unregister("slow")
	if disconnected != 1 || b.Count() != 1 {
		t.Fatalf("disconnects=%d, subscribers=%d", disconnected, b.Count())
	}
	if (<-slow).Content != "first" {
		t.Fatal("missing queued message")
	}
	if _, ok := <-slow; ok {
		t.Fatal("slow queue still open")
	}
	if (<-fast).Content != "first" || (<-fast).Content != "second" {
		t.Fatal("delivery order changed")
	}
}
