package room

import (
	"andrewka/chat/internal/client"
	"andrewka/chat/internal/message"
	"strconv"
	"testing"
	"time"
)

func TestSlowClientAndHistory(t *testing.T) {
	r := New()
	stop := make(chan struct{})
	defer close(stop)
	go r.Serve(stop)
	timeout := time.After(3 * time.Second)
	disconnected := make(chan struct{})
	slow := client.New("slow", "slow", func() { close(disconnected) })
	fast := client.New("fast", "fast", func() {})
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
	join := func(c *client.Client) <-chan message.Msg {
		var messages <-chan message.Msg
		checkProgress("registration", func() { messages = r.Join(c.Fullname(), c) })
		return messages
	}
	read := func(messages <-chan message.Msg) string {
		t.Helper()
		select {
		case m, ok := <-messages:
			if !ok {
				t.Fatal("unexpected disconnect")
			}
			return m.Content
		case <-timeout:
			t.Fatal("delivery blocked")
			return ""
		}
	}
	slowMessages := join(slow)
	fastMessages := join(fast)
	expect := func(messages <-chan message.Msg, want string) {
		t.Helper()
		if got := read(messages); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	expect(fastMessages, "В сети 2 пользователей")
	expect(fastMessages, "slow@slow подключился")
	expect(fastMessages, "fast@fast подключился")
	n := cap(slowMessages) + 10
	for i := 0; i < n; i++ {
		m := message.Msg{Content: strconv.Itoa(i)}
		checkProgress("broadcast", func() { r.Send(m) })
		if got := read(fastMessages); got != m.Content {
			t.Fatalf("got %s, want %d", got, i)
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
	select {
	case _, ok := <-slowMessages:
		if ok {
			t.Fatal("unexpected message after eviction")
		}
	case <-timeout:
		t.Fatal("queue still open after eviction")
	}
	r.Leave(slow.Fullname())
	expect(fastMessages, "slow@slow отключился")
	late := client.New("late", "late", func() {})
	lateMessages := join(late)
	expect(fastMessages, "late@late подключился")
	expect(lateMessages, "В сети 2 пользователей")
	// The last two entries are the departure and the new client's arrival.
	for i := n - message.HistorySize + 2; i < n; i++ {
		if got := read(lateMessages); got != strconv.Itoa(i) {
			t.Fatalf("history got %s, want %d", got, i)
		}
	}
	expect(lateMessages, "slow@slow отключился")
	expect(lateMessages, "late@late подключился")
	r.Leave(late.Fullname())
	expect(fastMessages, "late@late отключился")
	if _, ok := <-lateMessages; ok {
		t.Fatal("departing client received another message")
	}
}

func TestFanout(t *testing.T) {
	r := New()
	stop := make(chan struct{})
	defer close(stop)
	go r.Serve(stop)
	const count = 128
	clients := make([]*client.Client, count)
	queues := make([]<-chan message.Msg, count)
	for i := range clients {
		c := client.New(client.Addr(strconv.Itoa(i)), "test", func() {})
		clients[i] = c
		queues[i] = r.Join(c.Fullname(), c)
		<-queues[i] // Online count.
	}
	// Drain the join history and subsequent arrivals before the first batch.
	for i, messages := range queues {
		for _, joined := range clients[max(0, i+1-message.HistorySize):] {
			if msg := <-messages; msg.Content != joined.Fullname()+" подключился" {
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
					t.Fatalf("client %s missed message %d", clients[index].Fullname(), batch*100+i)
				}
			}
		}
	}
}

func TestDuplicateRegistrationKeepsOriginalQueue(t *testing.T) {
	r := New()
	stop := make(chan struct{})
	defer close(stop)
	go r.Serve(stop)

	c := client.New("local", "Alice", func() {})
	original := r.Join(c.Fullname(), c)
	<-original // Online count.
	<-original // Join announcement.

	duplicate := r.Join(c.Fullname(), client.New("other", "Bob", func() {}))
	if _, ok := <-duplicate; ok {
		t.Fatal("duplicate registration received a message")
	}
	want := message.Msg{Content: "hello"}
	r.Send(want)
	if got := <-original; got != want {
		t.Fatalf("original queue received %v, want %v", got, want)
	}
	r.Leave(c.Fullname())
	if _, ok := <-original; ok {
		t.Fatal("original queue still open")
	}
}

func TestIndependentRooms(t *testing.T) {
	a, b := New(), New()
	stop := make(chan struct{})
	defer close(stop)
	go a.Serve(stop)
	go b.Serve(stop)
	c := client.New("local", "Alice", func() {})
	first := a.Join("session", c)
	a.Send(message.Msg{Content: "only in A"})
	second := b.Join("session", c)
	b.Send(message.Msg{Content: "only in B"})
	a.Leave("session")
	b.Leave("session")
	for queue, want := range map[<-chan message.Msg]string{first: "only in A", second: "only in B"} {
		for _, expected := range []string{"В сети 1 пользователей", "Alice@local подключился", want} {
			if msg := <-queue; msg.Content != expected {
				t.Fatalf("got %q, want %q", msg.Content, expected)
			}
		}
		if msg, ok := <-queue; ok {
			t.Fatalf("unexpected message: %v", msg)
		}
	}
}
