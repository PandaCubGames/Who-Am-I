// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

// Package game holds the rules of one game of "Who Am I?" as a pure state
// machine: it takes intents from players and returns the messages to
// deliver, and never touches a connection. The server layer owns rooms,
// connections and delivery.
package game

import (
	"fmt"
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
	// round is the open question or guess being voted on; nil between
	// actions.
	round *voteRound
	// seq numbers questions and guesses within the game.
	seq int
}

type roundKind int

const (
	questionRound roundKind = iota
	guessRound
)

// voteRound is one open question or guess and the votes on it so far.
type voteRound struct {
	kind  roundKind
	id    string
	actor string
	text  string            // the question's text, or the guessed name
	votes map[string]string // voter id -> yes, no or not_sure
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

// Ask opens a question on the asker's turn and broadcasts question_asked.
// Every other connected player then votes on it.
func (g *Game) Ask(playerID, text string) ([]Outgoing, error) {
	if err := g.turnAction(playerID); err != nil {
		return nil, err
	}
	g.seq++
	g.round = &voteRound{
		kind:  questionRound,
		id:    fmt.Sprintf("q%d", g.seq),
		actor: playerID,
		text:  text,
		votes: make(map[string]string),
	}
	return []Outgoing{{Msg: protocol.NewQuestionAsked(protocol.QuestionAskedData{
		QuestionID: g.round.id,
		Asker:      playerID,
		Text:       text,
	})}}, nil
}

// turnAction checks that the game is playing, it is the player's turn and
// no vote is open, the gate for ask and guess.
func (g *Game) turnAction(playerID string) error {
	if g.phase == ended {
		return refuse(protocol.CodeNoGame, "the game has ended")
	}
	if g.phase != playing {
		return refuse(protocol.CodeNotYourTurn, "the game is still picking identities")
	}
	if g.round != nil {
		return refuse(protocol.CodeNotYourTurn, "votes are still open")
	}
	if g.players[g.turn].id != playerID {
		return refuse(protocol.CodeNotYourTurn, "it is not your turn")
	}
	return nil
}

// Vote records a player's vote on the open question or guess. Once every
// vote still needed is in, the round resolves.
func (g *Game) Vote(playerID string, d protocol.VoteData) ([]Outgoing, error) {
	if g.phase == ended {
		return nil, refuse(protocol.CodeNoGame, "the game has ended")
	}
	r := g.round
	if r == nil {
		return nil, refuse(protocol.CodeBadVote, "no vote is open")
	}
	roundID := d.QuestionID
	if r.kind == guessRound {
		roundID = d.GuessID
	}
	if roundID != r.id {
		return nil, refuse(protocol.CodeBadVote, "that vote is not open")
	}
	if playerID == r.actor {
		return nil, refuse(protocol.CodeBadVote, "you cannot vote on your own")
	}
	if _, voted := r.votes[playerID]; voted {
		return nil, refuse(protocol.CodeBadVote, "you already voted")
	}
	if r.kind == guessRound && d.Vote == protocol.VoteNotSure {
		return nil, refuse(protocol.CodeBadVote, "a guess takes only yes or no")
	}
	r.votes[playerID] = d.Vote
	if !g.roundComplete() {
		return nil, nil
	}
	return g.resolveRound(), nil
}

// roundComplete reports whether every connected player other than the
// actor has voted on the open round.
func (g *Game) roundComplete() bool {
	for _, p := range g.players {
		if !p.connected || p.id == g.round.actor {
			continue
		}
		if _, voted := g.round.votes[p.id]; !voted {
			return false
		}
	}
	return true
}

// resolveRound closes the open round: it broadcasts the tally and either
// passes the turn or, for a right guess that was the last one needed, ends
// the game.
func (g *Game) resolveRound() []Outgoing {
	r := g.round
	g.round = nil
	switch r.kind {
	case questionRound:
		var tally protocol.QuestionTally
		for _, v := range r.votes {
			switch v {
			case protocol.VoteYes:
				tally.Yes++
			case protocol.VoteNo:
				tally.No++
			case protocol.VoteNotSure:
				tally.NotSure++
			}
		}
		outs := []Outgoing{{Msg: protocol.NewVotes(protocol.VotesData{
			QuestionID: r.id,
			Asker:      r.actor,
			Tally:      tally,
		})}}
		return append(outs, g.passTurn()...)
	default:
		return g.resolveGuess(r)
	}
}

// Guess opens a guess on the guesser's turn and broadcasts guess_made.
// Every other connected player then votes yes or no on it.
func (g *Game) Guess(playerID, name string) ([]Outgoing, error) {
	if err := g.turnAction(playerID); err != nil {
		return nil, err
	}
	g.seq++
	g.round = &voteRound{
		kind:  guessRound,
		id:    fmt.Sprintf("g%d", g.seq),
		actor: playerID,
		text:  name,
		votes: make(map[string]string),
	}
	return []Outgoing{{Msg: protocol.NewGuessMade(protocol.GuessMadeData{
		GuessID:  g.round.id,
		PlayerID: playerID,
		Guess:    name,
	})}}, nil
}

// resolveGuess judges a guess once its votes are in: it is right when more
// than half of the votes cast say yes, and a tie is wrong. Everyone gets
// guess_result; the guesser's copy of a right one also carries their
// identity, and they then sit out the turns. The turn passes, unless the
// right guess was the last one the game was waiting for.
func (g *Game) resolveGuess(r *voteRound) []Outgoing {
	var tally protocol.GuessTally
	for _, v := range r.votes {
		if v == protocol.VoteYes {
			tally.Yes++
		} else {
			tally.No++
		}
	}
	correct := tally.Yes*2 > tally.Yes+tally.No
	result := protocol.GuessResultData{
		PlayerID: r.actor,
		Guess:    r.text,
		Correct:  correct,
		Tally:    tally,
	}
	actor := g.byID[r.actor]
	if !correct {
		return append([]Outgoing{{Msg: protocol.NewGuessResult(result)}}, g.passTurn()...)
	}
	actor.guessedRight = true
	// The guesser's copy reveals their identity; everyone else gets the
	// result without it.
	outs := make([]Outgoing, 0, len(g.players)+1)
	for _, p := range g.players {
		if !p.connected {
			continue
		}
		copy := result
		if p == actor {
			copy.Identity = actor.identity
		}
		outs = append(outs, Outgoing{To: p.id, Msg: protocol.NewGuessResult(copy)})
	}
	return append(outs, g.afterRightGuess()...)
}

// afterRightGuess ends the game once every connected player has guessed
// right, and passes the turn otherwise.
func (g *Game) afterRightGuess() []Outgoing {
	if out, over := g.endIfAllGuessed(); over {
		return out
	}
	return g.passTurn()
}

// endIfAllGuessed ends the game with all_guessed when no connected player
// is still guessing. A disconnected player cannot guess and does not hold
// the game open.
func (g *Game) endIfAllGuessed() ([]Outgoing, bool) {
	for _, p := range g.players {
		if p.connected && !p.guessedRight {
			return nil, false
		}
	}
	g.phase = ended
	return []Outgoing{{Msg: protocol.NewGameEnded(protocol.GameEndedData{
		Reason: protocol.EndAllGuessed,
	})}}, true
}

// Disconnect tells the game a player's connection closed. The player keeps
// their seat and the game goes on without them: their turn is skipped,
// votes stop waiting for them, and during picking their assignments are
// rewired. Only when fewer than two connected players remain does the game
// end, with player_left. A player the game does not know, or a game that
// has ended, is a no-op.
func (g *Game) Disconnect(playerID string) []Outgoing {
	p := g.byID[playerID]
	if p == nil || g.phase == ended || !p.connected {
		return nil
	}
	p.connected = false
	if len(g.Recipients()) < 2 {
		g.phase = ended
		return []Outgoing{{Msg: protocol.NewGameEnded(protocol.GameEndedData{
			Reason:   protocol.EndPlayerLeft,
			PlayerID: playerID,
		})}}
	}
	if g.phase == picking {
		return g.dropPicker(playerID)
	}
	var outs []Outgoing
	switch {
	case g.round != nil:
		// The round stops waiting for the dropped player; a vote they
		// already cast keeps counting. The actor's own disconnect changes
		// nothing here: the others still vote.
		if g.roundComplete() {
			outs = g.resolveRound()
		}
	case g.players[g.turn].id == playerID:
		outs = g.passTurn()
	}
	if g.phase == playing {
		if endOuts, over := g.endIfAllGuessed(); over {
			outs = append(outs, endOuts...)
		}
	}
	return outs
}

// dropPicker rewires the picking cycle around a player who disconnected
// during picking: the pick for them is dropped, and when the player they
// were to pick for still lacks a pick, that assignment passes to the
// player who was picking for the disconnected one, with a new pick_for.
// The last needed pick may already be in, which starts the turns.
func (g *Game) dropPicker(playerID string) []Outgoing {
	target := g.assign[playerID]
	delete(g.assign, playerID)
	delete(g.picks, playerID) // the identity picked for them is dropped
	// Whoever was picking for the dropped player has nothing to pick
	// there anymore.
	var freed string
	for picker, t := range g.assign {
		if t == playerID {
			delete(g.assign, picker)
			freed = picker
			break
		}
	}
	var outs []Outgoing
	// When the dropped player's own pick was still missing, the player
	// they were to pick for needs a new picker: the dropped player's own
	// picker when there was one, else any connected player with no pick
	// left to make (earlier disconnects guarantee one exists).
	if target != "" && g.picks[target] == "" {
		newPicker := freed
		if newPicker == "" {
			for _, p := range g.players {
				_, busy := g.assign[p.id]
				if p.connected && p.id != target && !busy {
					newPicker = p.id
					break
				}
			}
		}
		if newPicker != "" {
			g.assign[newPicker] = target
			outs = append(outs, Outgoing{To: newPicker, Msg: protocol.NewPickFor(target)})
		}
	}
	if g.picksComplete() {
		return append(outs, g.beginPlay()...)
	}
	return outs
}

// passTurn moves the turn to the next connected player in seat order who
// has not guessed right and announces it. It returns nothing when nobody
// is eligible.
func (g *Game) passTurn() []Outgoing {
	n := len(g.players)
	for i := 1; i <= n; i++ {
		p := g.players[(g.turn+i)%n]
		if p.connected && !p.guessedRight {
			g.turn = (g.turn + i) % n
			return []Outgoing{{Msg: protocol.NewTurn(p.id)}}
		}
	}
	return nil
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

// DisconnectedPlayers lists the players who disconnected during the game,
// so the server can clear their seats once it ends (a player outside a
// running game is removed from the room, the owner's lobby rule).
func (g *Game) DisconnectedPlayers() []string {
	var ids []string
	for _, p := range g.players {
		if !p.connected {
			ids = append(ids, p.id)
		}
	}
	return ids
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
