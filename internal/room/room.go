// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

// Package room holds the rooms players create, find and join, and the
// lobby state of each: members in seat order, the host and empty-room
// expiry. It is plain state with no I/O; the server layer owns
// connections and delivers messages.
package room

import (
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
)

// The reasons an operation can refuse, matching the protocol error codes
// the server answers with.
var (
	ErrRoomNotFound = errors.New("room not found")
	ErrBadPassword  = errors.New("wrong or missing password")
	ErrNameTaken    = errors.New("player name already taken in the room")
)

// codeAlphabet is the letters room codes draw from: uppercase without the
// easily confused I and O.
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ"

// codeLen is the length of a room code.
const codeLen = 4

// maxFindResults caps how many rooms one find lists.
const maxFindResults = 50

// emptyRoomTTL is how long a room with no connected member lives before
// the sweep removes it (the owner's answer on issue #5).
const emptyRoomTTL = 2 * time.Hour

// member is one seat in a room: a player id, the name they joined with,
// and whether their connection is open. In the lobby every member is
// connected, because a lobby disconnect removes the member; the flag is
// for the game change, where a mid-game disconnect keeps the seat.
type member struct {
	id        string
	name      string
	connected bool
}

// room is one live room. All fields are guarded by the registry's lock.
type room struct {
	code      string
	name      string
	password  string // empty when the room is open
	createdAt time.Time
	seq       int // last player id issued
	hostID    string
	members   []*member // seat order = join order

	// emptySince is when the last member left; zero while the room has
	// members.
	emptySince time.Time
}

// Registry holds every live room under one lock. Create one with
// NewRegistry.
type Registry struct {
	mu       sync.Mutex
	rnd      *rand.Rand
	now      func() time.Time
	alphabet string
	rooms    map[string]*room // by code
}

// NewRegistry returns an empty registry. rnd draws room codes and now
// stamps creation and emptiness; nil picks real randomness and the real
// clock, and tests inject their own.
func NewRegistry(rnd *rand.Rand, now func() time.Time) *Registry {
	if rnd == nil {
		rnd = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	if now == nil {
		now = time.Now
	}
	return &Registry{
		rnd:      rnd,
		now:      now,
		alphabet: codeAlphabet,
		rooms:    make(map[string]*room),
	}
}

// Create makes a room with a fresh unique code and seats the creator as
// its first member and host. It returns the room's code, the creator's
// player id and the roster. The input is assumed already validated by the
// protocol layer.
func (r *Registry) Create(name, playerName, password string) (code, playerID string, state protocol.RoomUpdateData, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sweep()
	code, err = r.drawCode()
	if err != nil {
		return "", "", protocol.RoomUpdateData{}, err
	}
	rm := &room{
		code:      code,
		name:      name,
		password:  password,
		createdAt: r.now(),
	}
	m := rm.seat(playerName)
	rm.hostID = m.id
	r.rooms[code] = rm
	return code, m.id, rm.state(), nil
}

// Join seats a new member at the end of the room's seat order. The code is
// matched case-insensitively. It returns the joiner's player id and the
// new roster, or ErrRoomNotFound, ErrBadPassword or ErrNameTaken without
// changing anything.
func (r *Registry) Join(code, playerName, password string) (roomCode, playerID string, state protocol.RoomUpdateData, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sweep()
	rm, ok := r.rooms[strings.ToUpper(code)]
	if !ok {
		return "", "", protocol.RoomUpdateData{}, ErrRoomNotFound
	}
	if rm.password != "" && password != rm.password {
		return "", "", protocol.RoomUpdateData{}, ErrBadPassword
	}
	for _, m := range rm.members {
		if m.name == playerName {
			return "", "", protocol.RoomUpdateData{}, ErrNameTaken
		}
	}
	m := rm.seat(playerName)
	rm.emptySince = time.Time{} // the room has a member again
	if len(rm.members) == 1 {
		// Everyone had left: the joiner revives the room and hosts it.
		rm.hostID = m.id
	}
	return rm.code, m.id, rm.state(), nil
}

// Find lists up to 50 live rooms, newest first. A query filters to rooms
// whose code matches it exactly or whose name contains it, both
// case-insensitive; an empty query lists all.
func (r *Registry) Find(query string) []protocol.RoomSummary {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sweep()
	query = strings.ToLower(query)
	matched := make([]*room, 0, len(r.rooms))
	for _, rm := range r.rooms {
		if query == "" ||
			strings.ToLower(rm.code) == query ||
			strings.Contains(strings.ToLower(rm.name), query) {
			matched = append(matched, rm)
		}
	}
	// Newest first; creation times from one clock can tie, so the code
	// breaks the tie to keep the order stable.
	for i := 1; i < len(matched); i++ {
		for j := i; j > 0 && newer(matched[j], matched[j-1]); j-- {
			matched[j], matched[j-1] = matched[j-1], matched[j]
		}
	}
	if len(matched) > maxFindResults {
		matched = matched[:maxFindResults]
	}
	out := make([]protocol.RoomSummary, len(matched))
	for i, rm := range matched {
		out[i] = protocol.RoomSummary{
			Code:        rm.code,
			Name:        rm.name,
			Players:     len(rm.members),
			HasPassword: rm.password != "",
		}
	}
	return out
}

// Leave removes a member from the room: in the lobby a player who
// disconnects is gone (the owner's rule), their seat disappears and their
// name is free again. When the host left, the longest-seated remaining
// member becomes host; when the last member left, the room's emptiness is
// stamped. It returns the new roster and whether the room (still) exists.
func (r *Registry) Leave(code, playerID string) (protocol.RoomUpdateData, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rm, ok := r.rooms[code]
	if !ok {
		return protocol.RoomUpdateData{}, false
	}
	for i, m := range rm.members {
		if m.id == playerID {
			rm.members = append(rm.members[:i], rm.members[i+1:]...)
			break
		}
	}
	if rm.hostID == playerID && len(rm.members) > 0 {
		rm.hostID = rm.members[0].id
	}
	if len(rm.members) == 0 {
		rm.emptySince = r.now()
	}
	return rm.state(), true
}

// Disconnect marks a member's connection closed while keeping their seat,
// for a disconnect during a running game: they stay in the room, shown to
// everyone as disconnected. When they were the host, the longest-seated
// connected member takes the host role (the owner's rule), so the room can
// still start the next game. It returns the new roster.
func (r *Registry) Disconnect(code, playerID string) (protocol.RoomUpdateData, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rm, ok := r.rooms[code]
	if !ok {
		return protocol.RoomUpdateData{}, false
	}
	for _, m := range rm.members {
		if m.id == playerID {
			m.connected = false
			break
		}
	}
	if rm.hostID == playerID {
		for _, m := range rm.members {
			if m.connected {
				rm.hostID = m.id
				break
			}
		}
	}
	return rm.state(), true
}

// Sweep removes every room that has been empty for two hours or more.
// Create, Join and Find sweep on their own; the server can also call this
// on a timer so abandoned rooms do not wait for the next request.
func (r *Registry) Sweep() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sweep()
}

// sweep removes expired rooms. Callers hold the lock.
func (r *Registry) sweep() {
	now := r.now()
	for code, rm := range r.rooms {
		if !rm.emptySince.IsZero() && now.Sub(rm.emptySince) >= emptyRoomTTL {
			delete(r.rooms, code)
		}
	}
}

// State returns a room's current roster, for a snapshot outside a change.
func (r *Registry) State(code string) (protocol.RoomUpdateData, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rm, ok := r.rooms[code]
	if !ok {
		return protocol.RoomUpdateData{}, false
	}
	return rm.state(), true
}

// drawCode draws random codes until one is free among live rooms. It
// fails only when every code is taken.
func (r *Registry) drawCode() (string, error) {
	n := 1
	for i := 0; i < codeLen; i++ {
		n *= len(r.alphabet)
	}
	if len(r.rooms) >= n {
		return "", fmt.Errorf("all %d room codes are in use", n)
	}
	buf := make([]byte, codeLen)
	for {
		for i := range buf {
			buf[i] = r.alphabet[r.rnd.Intn(len(r.alphabet))]
		}
		code := string(buf)
		if _, taken := r.rooms[code]; !taken {
			return code, nil
		}
	}
}

// seat appends a connected member with the next player id.
func (rm *room) seat(name string) *member {
	rm.seq++
	m := &member{id: fmt.Sprintf("p%d", rm.seq), name: name, connected: true}
	rm.members = append(rm.members, m)
	return m
}

// state snapshots the roster in seat order.
func (rm *room) state() protocol.RoomUpdateData {
	players := make([]protocol.RoomPlayer, len(rm.members))
	for i, m := range rm.members {
		players[i] = protocol.RoomPlayer{PlayerID: m.id, Name: m.name, Connected: m.connected}
	}
	return protocol.RoomUpdateData{
		Code:    rm.code,
		Name:    rm.name,
		Host:    rm.hostID,
		Players: players,
	}
}

// newer says whether a comes after b: created later, or at the same
// instant with the greater code.
func newer(a, b *room) bool {
	if !a.createdAt.Equal(b.createdAt) {
		return a.createdAt.After(b.createdAt)
	}
	return a.code > b.code
}
