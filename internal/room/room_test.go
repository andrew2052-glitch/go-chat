package room

import (
	"andrewka/chat/internal/message"
	"strconv"
	"testing"
	"time"
)

type inbox chan message.Msg

func (q inbox) trySend(m message.Msg) bool {
	select {
	case q <- m:
		return true
	default:
		return false
	}
}

func joinRoom(t *testing.T, r *Room, m Member) inbox {
	t.Helper()
	q := make(inbox, 2*message.HistorySize+1)
	if !r.Join(m, q.trySend, func() {}) {
		t.Fatal("unexpected duplicate")
	}
	return q
}

func expectEmpty(t *testing.T, q <-chan message.Msg) {
	t.Helper()
	select {
	case msg, ok := <-q:
		t.Fatalf("expected open empty queue, got %v, open=%t", msg, ok)
	default:
	}
}

func TestSlowClientAndHistory(t *testing.T) {
	r := New("test")
	stop := make(chan struct{})
	defer close(stop)
	go r.Serve(stop)
	timeout := time.After(3 * time.Second)
	disconnected := make(chan struct{})
	slow := Member{SessionID: "slow", DisplayName: "slow@slow"}
	fast := Member{SessionID: "fast", DisplayName: "fast@fast"}
	checkProgress := func(operation string, run func()) {
		t.Helper()
		done := make(chan struct{})
		go func() {
			run()
			close(done)
		}()
		select {
		case <-done:
		case <-timeout:
			t.Fatalf("%s blocked", operation)
		}
	}
	join := func(member Member, disconnect func()) <-chan message.Msg {
		messages := make(inbox, 2*message.HistorySize+1)
		checkProgress("registration", func() { r.Join(member, messages.trySend, disconnect) })
		return messages
	}
	read := func(messages <-chan message.Msg) message.Msg {
		t.Helper()
		select {
		case m, ok := <-messages:
			if !ok {
				t.Fatal("unexpected disconnect")
			}
			return m
		case <-timeout:
			t.Fatal("delivery blocked")
			return message.Msg{}
		}
	}
	slowMessages := join(slow, func() { close(disconnected) })
	fastMessages := join(fast, func() {})
	expect := func(messages <-chan message.Msg, want message.Msg) {
		t.Helper()
		if got := read(messages); got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	expect(fastMessages, message.Msg{Kind: message.Online, OnlineCount: 2})
	expect(fastMessages, message.Msg{Kind: message.Joined, From: "slow@slow"})
	expect(fastMessages, message.Msg{Kind: message.Joined, From: "fast@fast"})
	n := cap(slowMessages) + 10
	for i := 0; i < n; i++ {
		m := message.Msg{Content: strconv.Itoa(i)}
		checkProgress("broadcast", func() { r.Send(m) })
		if got := read(fastMessages); got != m {
			t.Fatalf("got %v, want %d", got, i)
		}
	}
	select {
	case <-disconnected:
	case <-timeout:
		t.Fatal("slow client still connected")
	}
	for i := 0; i < cap(slowMessages); i++ {
		read(slowMessages)
	}
	expectEmpty(t, slowMessages)
	r.Leave(slow.SessionID)
	expect(fastMessages, message.Msg{Kind: message.Left, From: "slow@slow"})
	late := Member{SessionID: "late", DisplayName: "late@late"}
	lateMessages := join(late, func() {})
	expect(fastMessages, message.Msg{Kind: message.Joined, From: "late@late"})
	expect(lateMessages, message.Msg{Kind: message.Online, OnlineCount: 2})
	// The last two entries are the departure and the new client's arrival.
	for i := n - message.HistorySize + 2; i < n; i++ {
		if got := read(lateMessages); got.Content != strconv.Itoa(i) {
			t.Fatalf("history got %v, want %d", got, i)
		}
	}
	expect(lateMessages, message.Msg{Kind: message.Left, From: "slow@slow"})
	expect(lateMessages, message.Msg{Kind: message.Joined, From: "late@late"})
	r.Leave(late.SessionID)
	expect(fastMessages, message.Msg{Kind: message.Left, From: "late@late"})
	expectEmpty(t, lateMessages)
}

func TestFanout(t *testing.T) {
	r := New("test")
	stop := make(chan struct{})
	defer close(stop)
	go r.Serve(stop)
	const count = 128
	clients := make([]Member, count)
	queues := make([]<-chan message.Msg, count)
	for i := range clients {
		c := Member{SessionID: strconv.Itoa(i), DisplayName: "test@" + strconv.Itoa(i)}
		clients[i] = c
		queues[i] = joinRoom(t, r, c)
		<-queues[i] // Online count.
	}
	// Drain the join history and subsequent arrivals before the first batch.
	for i, messages := range queues {
		for _, joined := range clients[max(0, i+1-message.HistorySize):] {
			if msg := <-messages; msg.Kind != message.Joined || msg.From != joined.DisplayName {
				t.Fatalf("unexpected join announcement: %v", msg)
			}
		}
	}
	for batch := 0; batch < 10; batch++ {
		for i := 0; i < 100; i++ {
			r.Send(message.Msg{Content: strconv.Itoa(batch*100 + i)})
		}
		for index, messages := range queues {
			for i := 0; i < 100; i++ {
				m, ok := <-messages
				if !ok || m.Content != strconv.Itoa(batch*100+i) {
					t.Fatalf("client %s missed message %d", clients[index].DisplayName, batch*100+i)
				}
			}
		}
	}
}

func TestDuplicateRegistrationKeepsOriginalQueue(t *testing.T) {
	r := New("test")
	stop := make(chan struct{})
	defer close(stop)
	go r.Serve(stop)

	c := Member{SessionID: "session", DisplayName: "Alice@local"}
	original := joinRoom(t, r, c)
	<-original // Online count.
	<-original // Join announcement.

	duplicate := make(inbox, 1)
	if r.Join(Member{SessionID: c.SessionID, DisplayName: "Bob@other"}, duplicate.trySend, func() {}) {
		t.Fatal("accepted duplicate")
	}
	expectEmpty(t, duplicate)
	want := message.Msg{Content: "hello"}
	r.Send(want)
	if got := <-original; got != want {
		t.Fatalf("original queue received %v, want %v", got, want)
	}
	r.Leave(c.SessionID)
	expectEmpty(t, original)
}

func TestIndependentRooms(t *testing.T) {
	a, b := New("test"), New("test")
	stop := make(chan struct{})
	defer close(stop)
	go a.Serve(stop)
	go b.Serve(stop)
	c := Member{SessionID: "session", DisplayName: "Alice@local"}
	first := joinRoom(t, a, c)
	a.Send(message.Msg{Content: "only in A"})
	second := joinRoom(t, b, c)
	b.Send(message.Msg{Content: "only in B"})
	a.Leave("session")
	b.Leave("session")
	for queue, want := range map[<-chan message.Msg]string{first: "only in A", second: "only in B"} {
		for _, expected := range []message.Msg{{Kind: message.Online, OnlineCount: 1}, {Kind: message.Joined, From: "Alice@local"}, {Content: want}} {
			if msg := <-queue; msg != expected {
				t.Fatalf("got %v, want %v", msg, expected)
			}
		}
		expectEmpty(t, queue)
	}
}
