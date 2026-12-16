// Package room coordinates membership, history and delivery for one chat.
package room

import (
	"fmt"

	"andrewka/chat/internal/broadcaster"
	"andrewka/chat/internal/client"
	"andrewka/chat/internal/message"
)

type joinRequest struct {
	id     string
	client *client.Client
	queue  chan message.Msg
}

type Room struct {
	entering chan joinRequest
	leaving  chan string
	messages chan message.Msg
}

func New() *Room {
	return &Room{
		entering: make(chan joinRequest),
		leaving:  make(chan string),
		messages: make(chan message.Msg),
	}
}

// Join returns a closed channel for a duplicate session ID.
func (r *Room) Join(id string, c *client.Client) <-chan message.Msg {
	// Reserve space for the count, history and live traffic.
	queue := make(chan message.Msg, 2*message.HistorySize+1)
	r.entering <- joinRequest{id, c, queue}
	return queue
}

func (r *Room) Leave(id string)      { r.leaving <- id }
func (r *Room) Send(msg message.Msg) { r.messages <- msg }

// Serve serializes room events. Stop it after all connection handlers have left.
func (r *Room) Serve(stop <-chan struct{}) {
	delivery := broadcaster.New()
	// Keep the name until Leave, even when a full queue causes early eviction.
	members := make(map[string]string)
	var recent history
	publish := func(msg message.Msg) {
		delivery.Broadcast(msg)
		recent.add(msg)
	}

	for {
		select {
		case <-stop:
			return
		case msg := <-r.messages:
			publish(msg)
		case req := <-r.entering:
			if _, exists := members[req.id]; exists {
				close(req.queue)
				continue
			}
			name := req.client.Fullname()
			members[req.id] = name
			// The new member receives its own announcement once, through history.
			publish(message.Msg{From: "Server", Content: name + " подключился"})
			delivery.Register(req.id, req.queue, req.client.Disconnect)
			delivery.Send(req.id, message.Msg{From: "Server", Content: fmt.Sprintf("В сети %d пользователей", delivery.Count())})
			for msg := range recent.all() {
				delivery.Send(req.id, msg)
			}
		case id := <-r.leaving:
			if name, ok := members[id]; ok {
				delete(members, id)
				delivery.Unregister(id)
				publish(message.Msg{From: "Server", Content: name + " отключился"})
			}
		}
	}
}
