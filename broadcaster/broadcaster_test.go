package broadcaster

import (
	"andrewka/chat/client"
	"andrewka/chat/message"
	"strconv"
	"testing"
	"time"
)

func TestSlowClientAndHistory(t *testing.T) {
	b := New()
	stop := make(chan struct{})
	defer close(stop)
	go b.Serve(stop)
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
	join := func(c *client.Client) {
		checkProgress("registration", func() { b.Register(c) })
	}
	read := func(c *client.Client) string {
		t.Helper()
		select {
		case m, ok := <-c.InMsg:
			if !ok {
				t.Fatal("unexpected disconnect")
			}
			return m.Content
		case <-timeout:
			t.Fatal("delivery blocked")
			return ""
		}
	}
	join(slow)
	join(fast)
	expect := func(c *client.Client, want string) {
		t.Helper()
		if got := read(c); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	expect(fast, "В сети 2 пользователей")
	expect(fast, "slow@slow подключился")
	expect(fast, "fast@fast подключился")
	n := cap(slow.InMsg) + 10
	for i := 0; i < n; i++ {
		m := message.Msg{Content: strconv.Itoa(i)}
		checkProgress("broadcast", func() { b.Broadcast(m) })
		if got := read(fast); got != m.Content {
			t.Fatalf("got %s, want %d", got, i)
		}
	}
	select {
	case <-disconnected:
	case <-timeout:
		t.Fatal("slow client still connected")
	}
	b.Unregister(slow)
	expect(fast, "slow@slow отключился")
	late := client.New("late", "late", func() {})
	join(late)
	expect(fast, "late@late подключился")
	expect(late, "В сети 2 пользователей")
	// The last two entries are the departure and the new client's arrival.
	for i := n - message.HistorySize + 2; i < n; i++ {
		if got := read(late); got != strconv.Itoa(i) {
			t.Fatalf("history got %s, want %d", got, i)
		}
	}
	expect(late, "slow@slow отключился")
	expect(late, "late@late подключился")
	b.Unregister(late)
	expect(fast, "late@late отключился")
	if _, ok := <-late.InMsg; ok {
		t.Fatal("departing client received another message")
	}
}

func TestFanout(t *testing.T) {
	b := New()
	stop := make(chan struct{})
	defer close(stop)
	go b.Serve(stop)
	const count = 128
	clients := make([]*client.Client, count)
	for i := range clients {
		c := client.New(client.Addr(strconv.Itoa(i)), "test", func() {})
		clients[i] = c
		b.Register(c)
		<-c.InMsg // Online count.
	}
	// Drain the join history and subsequent arrivals before the first batch.
	for i, c := range clients {
		for _, joined := range clients[max(0, i+1-message.HistorySize):] {
			if msg := <-c.InMsg; msg.Content != joined.Fullname()+" подключился" {
				t.Fatalf("unexpected join announcement: %v", msg)
			}
		}
	}
	for batch := 0; batch < 10; batch++ {
		for i := 0; i < 100; i++ {
			b.Broadcast(message.Msg{Content: strconv.Itoa(batch*100 + i)})
		}
		for _, c := range clients {
			for i := 0; i < 100; i++ {
				m, ok := <-c.InMsg
				if !ok || m.Content != strconv.Itoa(batch*100+i) {
					t.Fatalf("client %s missed message %d", c.Addr, batch*100+i)
				}
			}
		}
	}
}
