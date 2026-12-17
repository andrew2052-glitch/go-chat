package server

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"

	"andrewka/chat/internal/message"
	"andrewka/chat/internal/room"
)

func TestOutboxDrain(t *testing.T) {
	o := newOutbox(2)
	first, second := message.Msg{Content: "first"}, message.Msg{Content: "second"}
	if !o.TrySend(first) || !o.TrySend(second) || o.TrySend(first) {
		t.Fatal("queue capacity not respected")
	}
	o.close()
	var got []message.Msg
	err := o.writeLoop(context.Background(), func(m message.Msg) error { got = append(got, m); return nil })
	if err != nil || !slices.Equal(got, []message.Msg{first, second}) || o.TrySend(first) {
		t.Fatalf("drain: %v, %v", got, err)
	}
}

func TestOutboxAbort(t *testing.T) {
	for _, cancelFirst := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		o := newOutbox(2)
		o.TrySend(message.Msg{})
		o.TrySend(message.Msg{})
		failed := errors.New("write failed")
		if cancelFirst {
			cancel()
		}
		calls := 0
		err := o.writeLoop(ctx, func(message.Msg) error { calls++; return failed })
		cancel()
		if cancelFirst && (err != nil || calls != 0) {
			t.Fatalf("canceled writer: %d calls, %v", calls, err)
		}
		if !cancelFirst && (err != failed || calls != 1) {
			t.Fatalf("failed writer: %d calls, %v", calls, err)
		}
		if o.TrySend(message.Msg{}) {
			t.Fatal("accepted after writer stopped")
		}
	}
}

func TestOutboxConcurrentClose(t *testing.T) {
	const count = 32
	o := newOutbox(count)
	start := make(chan struct{})
	var wg sync.WaitGroup
	accepted := make(chan string, count)
	for i := range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			value := strconv.Itoa(i)
			if o.TrySend(message.Msg{Content: value}) {
				accepted <- value
			}
		}()
	}
	close(start)
	o.close()
	wg.Wait()
	close(accepted)
	want := make(map[string]bool)
	for v := range accepted {
		want[v] = true
	}
	err := o.writeLoop(context.Background(), func(m message.Msg) error {
		if !want[m.Content] {
			t.Fatalf("unexpected message: %v", m)
		}
		delete(want, m.Content)
		return nil
	})
	if err != nil || len(want) != 0 {
		t.Fatalf("missing messages: %v, %v", want, err)
	}
}

func TestOutboxSharedByRooms(t *testing.T) {
	o := newOutbox(outboxCapacity)
	a, b := room.New(), room.New()
	stop := make(chan struct{})
	defer close(stop)
	go a.Serve(stop)
	go b.Serve(stop)
	member := room.Member{SessionID: "one", DisplayName: "Ann"}
	for _, r := range []*room.Room{a, b} {
		if !r.Join(member, o.TrySend, func() { t.Error("unexpected disconnect") }) {
			t.Fatal("join rejected")
		}
		<-o.queue // Online count.
		<-o.queue // Join announcement.
	}
	a.Leave(member.SessionID)
	b.Send(message.Msg{Content: "still here"})
	b.Leave(member.SessionID)
	select {
	case m := <-o.queue:
		if m.Content != "still here" {
			t.Fatalf("unexpected message: %v", m)
		}
	default:
		t.Fatal("leaving one room interrupted the other")
	}
}
