package server

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"andrewka/chat/internal/framing"
	"andrewka/chat/internal/message"
	"andrewka/chat/internal/protocol"
	"andrewka/chat/internal/room"
)

func TestOutboxDrain(t *testing.T) {
	o := newOutbox(2)
	first, second := []byte("first"), []byte("second")
	if !o.TrySend(first) || !o.TrySend(second) || o.TrySend(first) {
		t.Fatal("queue capacity not respected")
	}
	o.close()
	var got [][]byte
	err := o.writeLoop(context.Background(), func(m []byte) error { got = append(got, m); return nil })
	if err != nil || !slices.EqualFunc(got, [][]byte{first, second}, bytes.Equal) || o.TrySend(first) {
		t.Fatalf("drain: %v, %v", got, err)
	}
}

func TestOutboxAbort(t *testing.T) {
	for _, cancelFirst := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		o := newOutbox(2)
		o.TrySend([]byte("data"))
		o.TrySend([]byte("data"))
		failed := errors.New("write failed")
		if cancelFirst {
			cancel()
		}
		calls := 0
		err := o.writeLoop(ctx, func([]byte) error { calls++; return failed })
		cancel()
		if cancelFirst && (err != nil || calls != 0) {
			t.Fatalf("canceled writer: %d calls, %v", calls, err)
		}
		if !cancelFirst && (err != failed || calls != 1) {
			t.Fatalf("failed writer: %d calls, %v", calls, err)
		}
		if o.TrySend([]byte("data")) {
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
			if o.TrySend([]byte(value)) {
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
	err := o.writeLoop(context.Background(), func(m []byte) error {
		if !want[string(m)] {
			t.Fatalf("unexpected message: %v", m)
		}
		delete(want, string(m))
		return nil
	})
	if err != nil || len(want) != 0 {
		t.Fatalf("missing messages: %v, %v", want, err)
	}
}

func TestOutboxSharedByRooms(t *testing.T) {
	o := newOutbox(outboxCapacity)
	h := &connHandler{out: o}
	a, b := room.New(testRoomID), room.New("01945f12-2a81-7000-8000-0123456789ab")
	stop := make(chan struct{})
	defer close(stop)
	go a.Serve(stop)
	go b.Serve(stop)
	member := room.Member{SessionID: "one", UserID: "01945f12-2a83-7000-8000-0123456789ab", DisplayName: "Ann"}
	for _, r := range []*room.Room{a, b} {
		if !r.Join(member, h.roomSender(r.ID()), func() { t.Error("unexpected disconnect") }) {
			t.Fatal("join rejected")
		}
		<-o.queue // Online count.
		<-o.queue // Join announcement.
	}
	a.Leave(member.SessionID)
	b.Send(message.Msg{ID: "01945f12-2a82-7000-8000-0123456789ab", From: "Ann", UserID: member.UserID, CreatedAt: time.Now().UTC(), Content: "still here"})
	b.Leave(member.SessionID)
	select {
	case data := <-o.queue:
		env, err := protocol.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		m, err := protocol.MessageCreated.Decode(env)
		if err != nil || m.RoomID != b.ID() || m.Content != "still here" {
			t.Fatalf("unexpected message: %v", m)
		}
	default:
		t.Fatal("leaving one room interrupted the other")
	}
}

func TestOutboxSharedBuffer(t *testing.T) {
	const payload = `{"content":"Привет"}`
	data := []byte(payload)
	var wg sync.WaitGroup
	for range 2 {
		o := newOutbox(1)
		if !o.TrySend(data) {
			t.Fatal("enqueue failed")
		}
		o.close()
		wg.Add(1)
		go func() {
			defer wg.Done()
			var dst bytes.Buffer
			framer := framing.NewLineFramer(&dst, 1024)
			if err := o.writeLoop(context.Background(), framer.WriteFrame); err != nil {
				t.Error(err)
			}
			if dst.String() != payload+"\n" {
				t.Errorf("unexpected frame %q", dst.String())
			}
		}()
	}
	wg.Wait()
	if string(data) != payload {
		t.Fatal("shared payload was modified")
	}
}
