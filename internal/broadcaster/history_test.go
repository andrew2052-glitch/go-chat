package broadcaster

import (
	"andrewka/chat/internal/message"
	"slices"
	"strconv"
	"testing"
)

func TestHistoryOrder(t *testing.T) {
	var h history
	var sent []message.Msg
	for i := 0; i <= 3*message.HistorySize; i++ {
		want := sent[max(0, len(sent)-message.HistorySize):]
		if got := slices.Collect(h.all()); !slices.Equal(got, want) {
			t.Fatalf("after %d messages: got %v, want %v", i, got, want)
		}
		msg := message.Msg{From: "Alice", Content: strconv.Itoa(i)}
		h.add(msg)
		sent = append(sent, msg)
	}
}

func TestHistoryEarlyExit(t *testing.T) {
	var h history
	first := message.Msg{Content: "first"}
	second := message.Msg{Content: "second"}
	h.add(first)
	h.add(second)

	for msg := range h.all() {
		if msg != first {
			t.Fatalf("got %v, want %v", msg, first)
		}
		break
	}

	if got := slices.Collect(h.all()); !slices.Equal(got, []message.Msg{first, second}) {
		t.Fatalf("history changed after break: %v", got)
	}
}
