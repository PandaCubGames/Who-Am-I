// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

// Package game holds the rules of one game of "Who Am I?" as a pure state
// machine: it takes intents from players and returns the messages to
// deliver, and never touches a connection. The server layer owns rooms,
// connections and delivery.
package game

import (
	"math/rand"
	"time"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
)

// Member is one room member offered to a starting game, in seat order.
type Member struct {
	ID        string
	Name      string
	Connected bool
}

// RuleError is a game rule refusing an intent, carrying the protocol error
// code the server answers with. The game is unchanged.
type RuleError struct {
	Code   protocol.ErrorCode
	Reason string
}

func (e *RuleError) Error() string {
	return string(e.Code) + ": " + e.Reason
}

func refuse(code protocol.ErrorCode, reason string) error {
	return &RuleError{Code: code, Reason: reason}
}

// Outgoing is one message the server must deliver: to one player, or to
// every connected player in the game when To is empty.
type Outgoing struct {
	To  string
	Msg protocol.Message
}

type phase int

const (
	picking phase = iota
	playing
	ended
)

// player is one seat in the game. Seat order is the room's seat order at
// start_game.
type player struct {
	id, name     string
	connected    bool
	guessedRight bool
	identity     string // picked for them; empty until their pick is in
}

// Game is one game of "Who Am I?" in one room. Create one with
// StartInRoom. The caller serializes access; Game has no lock of its own.
type Game struct {
	rnd     *rand.Rand
	phase   phase
	players []*player // seat order
	byID    map[string]*player
}

// StartInRoom starts a game from a start_game message. current is the
// room's existing game, nil when there is none; callerID is the sender and
// hostID the room's host. The game's players are the members connected at
// this moment, in seat order; it refuses with not_host, too_few_players
// (fewer than two connected members) or game_in_progress (current exists
// and is not done). rnd seeds identity assignment; nil draws real
// randomness, and tests inject their own.
func StartInRoom(current *Game, callerID, hostID string, members []Member, rnd *rand.Rand) (*Game, []Outgoing, error) {
	if current != nil && !current.Done() {
		return nil, nil, refuse(protocol.CodeGameInProgress, "a game is already running in the room")
	}
	if callerID != hostID {
		return nil, nil, refuse(protocol.CodeNotHost, "only the host starts a game")
	}
	if rnd == nil {
		rnd = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	g := &Game{rnd: rnd, phase: picking, byID: make(map[string]*player)}
	for _, m := range members {
		if !m.Connected {
			continue
		}
		p := &player{id: m.ID, name: m.Name, connected: true}
		g.players = append(g.players, p)
		g.byID[p.id] = p
	}
	if len(g.players) < 2 {
		return nil, nil, refuse(protocol.CodeTooFewPlayers, "a game needs at least two connected players")
	}
	return g, nil, nil
}

// Done reports whether the game has ended. A new game may then be started
// in the room.
func (g *Game) Done() bool { return g.phase == ended }

// Has reports whether the player is in this game. A member who joined the
// room after the game started is not.
func (g *Game) Has(playerID string) bool {
	_, ok := g.byID[playerID]
	return ok
}

// Recipients lists the connected players, the audience of a broadcast
// Outgoing (one with an empty To).
func (g *Game) Recipients() []string {
	ids := make([]string, 0, len(g.players))
	for _, p := range g.players {
		if p.connected {
			ids = append(ids, p.id)
		}
	}
	return ids
}
