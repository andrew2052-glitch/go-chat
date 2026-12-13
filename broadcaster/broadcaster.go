package broadcaster

import (
	"andrewka/chat/client"
	"andrewka/chat/message"
	"fmt"
)

type Broadcaster struct {
	Entering chan *client.Client
	Leaving  chan *client.Client
	Messages chan message.Msg
}

func New() *Broadcaster {
	return &Broadcaster{
		Entering: make(chan *client.Client),
		Leaving:  make(chan *client.Client),
		Messages: make(chan message.Msg),
	}
}

// Serve owns all client queues. Stop it only after all handlers have left.
func (b *Broadcaster) Serve(stop <-chan struct{}) {
	clients := make(map[*client.Client]struct{})
	var history [message.HistorySize]message.Msg
	first, size := 0, 0

	remove := func(c *client.Client) {
		if _, ok := clients[c]; ok {
			delete(clients, c)
			close(c.InMsg)
		}
	}
	enqueue := func(c *client.Client, m message.Msg) bool {
		select {
		case c.InMsg <- m:
			return true
		default:
			c.Disconnect()
			remove(c)
			return false
		}
	}
	for {
		select {
		case <-stop:
			return
		case msg := <-b.Messages:
			for c := range clients {
				enqueue(c, msg)
			}
			history[(first+size)%len(history)] = msg
			if size < len(history) {
				size++
			} else {
				first = (first + 1) % len(history)
			}
		case c := <-b.Entering:
			clients[c] = struct{}{}
			if !enqueue(c, message.Msg{From: "Server", Content: fmt.Sprintf("В сети %d пользователей", len(clients))}) {
				continue
			}
			for i := 0; i < size; i++ {
				if !enqueue(c, history[(first+i)%len(history)]) {
					break
				}
			}
		case c := <-b.Leaving:
			remove(c)
		}
	}
}
