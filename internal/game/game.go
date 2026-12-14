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

	// Picking state: assign maps each picker to the player they pick an
	// identity for (a random single cycle at start, rewired when a picker
	// disconnects), and picks holds the submitted identities by the player
	// they are for. Both empty once the game is playing.
	assign map[string]string
	picks  map[string]string

	// turn is the seat index of the player whose turn it is.
	turn int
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
	return g, g.assignPicks(), nil
}

// assignPicks deals the identity assignments as a random single cycle over
// the players: shuffled, each picks for the next one, wrapping around. So
// nobody picks for themselves and everyone is picked for exactly once, for
// any count from two up. It returns one pick_for per player.
func (g *Game) assignPicks() []Outgoing {
	g.assign = make(map[string]string, len(g.players))
	g.picks = make(map[string]string, len(g.players))
	perm := g.rnd.Perm(len(g.players))
	out := make([]Outgoing, 0, len(g.players))
	for i, pi := range perm {
		picker := g.players[pi]
		target := g.players[perm[(i+1)%len(perm)]]
		g.assign[picker.id] = target.id
		out = append(out, Outgoing{To: picker.id, Msg: protocol.NewPickFor(target.id)})
	}
	return out
}

// Pick records the identity a player picked for their assigned player. A
// second pick before the game moves on replaces the first. Once every pick
// the game still needs is in, the game moves to turns and every player
// gets their game_started.
func (g *Game) Pick(playerID, identity string) ([]Outgoing, error) {
	if g.phase == ended {
		return nil, refuse(protocol.CodeNoGame, "the game has ended")
	}
	if g.phase != picking {
		return nil, refuse(protocol.CodeNotYourTurn, "picking is over")
	}
	target, ok := g.assign[playerID]
	if !ok {
		return nil, refuse(protocol.CodeNotYourTurn, "you have no identity to pick")
	}
	g.picks[target] = identity
	if !g.picksComplete() {
		return nil, nil
	}
	return g.beginPlay(), nil
}

// picksComplete reports whether every assigned pick has an identity.
func (g *Game) picksComplete() bool {
	for _, target := range g.assign {
		if g.picks[target] == "" {
			return false
		}
	}
	return true
}

// beginPlay moves the game from picking to turns: it seals the picked
// identities and builds each player's game_started, which lists every
// identity the recipient may see and leaves out their own.
func (g *Game) beginPlay() []Outgoing {
	for target, identity := range g.picks {
		g.byID[target].identity = identity
	}
	g.assign, g.picks = nil, nil
	g.phase = playing
	// The first turn goes to the first seat, skipping anyone who
	// disconnected during picking.
	for i, p := range g.players {
		if p.connected {
			g.turn = i
			break
		}
	}

	roster := make([]protocol.GamePlayer, len(g.players))
	for i, p := range g.players {
		roster[i] = protocol.GamePlayer{PlayerID: p.id, Name: p.name}
	}
	first := g.players[g.turn].id
	out := make([]Outgoing, 0, len(g.players))
	for _, to := range g.players {
		if !to.connected {
			continue
		}
		others := make([]protocol.OtherIdentity, 0, len(g.players)-1)
		for _, p := range g.players {
			if p == to || p.identity == "" {
				continue
			}
			others = append(others, protocol.OtherIdentity{PlayerID: p.id, Name: p.name, Identity: p.identity})
		}
		out = append(out, Outgoing{To: to.id, Msg: protocol.NewGameStarted(protocol.GameStartedData{
			Players: roster,
			Others:  others,
			Turn:    first,
		})})
	}
	return out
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
