// Package room coordinates membership, history and delivery for one chat.
package room

import (
	"andrewka/chat/internal/broadcaster"
	"andrewka/chat/internal/message"
)

// Member identifies a session and its display name in the room.
type Member struct {
	SessionID   string
	UserID      string
	DisplayName string
}

type joinRequest struct {
	member     Member
	disconnect func()
	trySend    func(message.Msg) bool
	accepted   chan bool
}

type Room struct {
	id       string
	entering chan joinRequest
	leaving  chan string
	messages chan message.Msg
}

func (r *Room) ID() string { return r.id }

func New(id string) *Room {
	return &Room{
		id:       id,
		entering: make(chan joinRequest),
		leaving:  make(chan string),
		messages: make(chan message.Msg),
	}
}

// Join returns false for a duplicate session. Both callbacks must be non-blocking.
// The connection retains ownership of its outgoing queue.
func (r *Room) Join(member Member, trySend func(message.Msg) bool, disconnect func()) bool {
	accepted := make(chan bool, 1)
	r.entering <- joinRequest{member: member, trySend: trySend, disconnect: disconnect, accepted: accepted}
	return <-accepted
}

func (r *Room) Leave(id string)      { r.leaving <- id }
func (r *Room) Send(msg message.Msg) { r.messages <- msg }

// Serve serializes room events. Stop it after all connection handlers have left.
func (r *Room) Serve(stop <-chan struct{}) {
	delivery := broadcaster.New()
	// Keep the member until Leave, even when a full queue causes early eviction.
	members := make(map[string]Member)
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
				req.accepted <- false
				continue
			}
			members[id] = req.member
			// The new member receives its own announcement once, through history.
			publish(message.Msg{Kind: message.Joined, UserID: req.member.UserID, From: req.member.DisplayName})
			delivery.Register(id, req.trySend, req.disconnect)
			delivery.Send(id, message.Msg{Kind: message.Online, OnlineCount: delivery.Count()})
			for msg := range recent.all() {
				delivery.Send(id, msg)
			}
			req.accepted <- true
		case id := <-r.leaving:
			if member, ok := members[id]; ok {
				delete(members, id)
				delivery.Unregister(id)
				publish(message.Msg{Kind: message.Left, UserID: member.UserID, From: member.DisplayName})
			}
		}
	}
}
