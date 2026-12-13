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
	join := func(c *client.Client) {
		t.Helper()
		select {
		case b.Entering <- c:
		case <-timeout:
			t.Fatal("registration blocked")
		}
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
	read(fast)
	n := cap(slow.InMsg) + 10
	for i := 0; i < n; i++ {
		m := message.Msg{Content: strconv.Itoa(i)}
		select {
		case b.Messages <- m:
		case <-timeout:
			t.Fatal("broadcast blocked")
		}
		if got := read(fast); got != m.Content {
			t.Fatalf("got %s, want %d", got, i)
		}
	}
	select {
	case <-disconnected:
	case <-timeout:
		t.Fatal("slow client still connected")
	}
	b.Leaving <- slow
	late := client.New("late", "late", func() {})
	join(late)
	read(late)
	for i := n - message.HistorySize; i < n; i++ {
		if got := read(late); got != strconv.Itoa(i) {
			t.Fatalf("history got %s, want %d", got, i)
		}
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
		b.Entering <- c
		<-c.InMsg
	}
	for batch := 0; batch < 10; batch++ {
		for i := 0; i < 100; i++ {
			b.Messages <- message.Msg{Content: strconv.Itoa(batch*100 + i)}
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
