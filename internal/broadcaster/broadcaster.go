package broadcaster

import (
	"andrewka/chat/internal/client"
	"andrewka/chat/internal/message"
	"fmt"
)

type registration struct {
	client   *client.Client
	messages chan message.Msg
}

type Broadcaster struct {
	entering chan registration
	leaving  chan *client.Client
	messages chan message.Msg
}

func New() *Broadcaster {
	return &Broadcaster{
		entering: make(chan registration),
		leaving:  make(chan *client.Client),
		messages: make(chan message.Msg),
	}
}

// Register returns the client's incoming messages. A duplicate registration
// returns a closed channel and leaves the original queue intact.
func (b *Broadcaster) Register(c *client.Client) <-chan message.Msg {
	// Reserve room for the online count, full history and live traffic.
	messages := make(chan message.Msg, 2*message.HistorySize+1)
	b.entering <- registration{client: c, messages: messages}
	return messages
}

// Unregister waits until Serve accepts the removal request.
func (b *Broadcaster) Unregister(c *client.Client) {
	b.leaving <- c
}

// Broadcast waits until Serve accepts the message, not until clients receive it.
func (b *Broadcaster) Broadcast(msg message.Msg) {
	b.messages <- msg
}

// Serve owns all client queues. Stop it only after all handlers have left.
func (b *Broadcaster) Serve(stop <-chan struct{}) {
	clients := make(map[*client.Client]chan message.Msg)
	var recent history

	remove := func(c *client.Client) {
		if messages, ok := clients[c]; ok {
			delete(clients, c)
			close(messages)
		}
	}
	enqueue := func(c *client.Client, m message.Msg) bool {
		select {
		case clients[c] <- m:
			return true
		default:
			c.Disconnect()
			remove(c)
			return false
		}
	}

	broadcast := func(msg message.Msg) {
		for c := range clients {
			enqueue(c, msg)
		}
		recent.add(msg)
	}

	for {
		select {
		case <-stop:
			return
		case msg := <-b.messages:
			broadcast(msg)
		case reg := <-b.entering:
			c := reg.client
			if _, exists := clients[c]; exists {
				close(reg.messages)
				continue
			}
			// The new client receives its own join announcement through history.
			broadcast(message.Msg{From: "Server", Content: c.Fullname() + " подключился"})
			clients[c] = reg.messages
			if !enqueue(c, message.Msg{From: "Server", Content: fmt.Sprintf("В сети %d пользователей", len(clients))}) {
				continue
			}
			for msg := range recent.all() {
				if !enqueue(c, msg) {
					break
				}
			}
		case c := <-b.leaving:
			// Even an evicted client has one Unregister call from its handler.
			remove(c)
			broadcast(message.Msg{From: "Server", Content: c.Fullname() + " отключился"})
		}
	}
}
