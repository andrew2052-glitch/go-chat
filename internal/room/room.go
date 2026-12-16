// Package room coordinates membership, history and delivery for one chat.
package room

import (
	"fmt"

	"andrewka/chat/internal/broadcaster"
	"andrewka/chat/internal/message"
)

// Member identifies a session and its display name in the room.
type Member struct {
	SessionID   string
	DisplayName string
}

type joinRequest struct {
	member     Member
	disconnect func()
	queue      chan message.Msg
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

// Join forwards disconnect to the broadcaster for slow-reader eviction.
// The callback must be non-nil and non-blocking.
// Join returns a closed channel for a duplicate session ID.
func (r *Room) Join(member Member, disconnect func()) <-chan message.Msg {
	// Reserve space for the count, history and live traffic.
	queue := make(chan message.Msg, 2*message.HistorySize+1)
	r.entering <- joinRequest{member: member, disconnect: disconnect, queue: queue}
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
			id := req.member.SessionID
			if _, exists := members[id]; exists {
				close(req.queue)
				continue
			}
			name := req.member.DisplayName
			members[id] = name
			// The new member receives its own announcement once, through history.
			publish(message.Msg{From: "Server", Content: name + " подключился"})
			delivery.Register(id, req.queue, req.disconnect)
			delivery.Send(id, message.Msg{From: "Server", Content: fmt.Sprintf("В сети %d пользователей", delivery.Count())})
			for msg := range recent.all() {
				delivery.Send(id, msg)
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
