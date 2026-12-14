// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package server

import (
	"context"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
	"github.com/coder/websocket"
)

// questionEvent and guessEvent are one line of a player's history, as a
// client rebuilds it from the broadcasts.
type questionEvent struct {
	Text  string
	Tally protocol.QuestionTally
}

type guessEvent struct {
	Guess   string
	Correct bool
	Tally   protocol.GuessTally
}

// history is everything one client knows about every player's game.
type history struct {
	Questions map[string][]questionEvent
	Guesses   map[string][]guessEvent
}

// e2eClient is one simulated player: its connection, id, rebuilt history,
// and the leak check over every message it receives.
type e2eClient struct {
	conn     *websocket.Conn
	id       string
	identity string // their own identity, which no message may leak early
	history  *history
	texts    map[string]string // question/guess id -> its text
	openID   string            // the id of the vote currently open
	lastTurn string            // the player the last turn message named
	revealed bool              // their own right guess arrived
}

// read takes the client's next message, feeds the history, and checks that
// nothing leaked the client's own identity before its right guess. A
// guess_made or guess_result about the client itself only echoes the guess
// the client sent, so those are not leaks.
func (c *e2eClient) read(t *testing.T, ctx context.Context, wantType string) {
	t.Helper()
	raw := wantMessage(t, ctx, c.conn, wantType)
	about := ""
	switch wantType {
	case protocol.TypeGuessMade, protocol.TypeGuessResult:
		var d struct {
			PlayerID string `json:"player_id"`
		}
		decodeInto(t, raw, &d)
		about = d.PlayerID
	}
	if !c.revealed && about != c.id && strings.Contains(string(raw), c.identity) {
		t.Fatalf("client %s received its own identity %q before its right guess: %s", c.id, c.identity, raw)
	}
	switch wantType {
	case protocol.TypeQuestionAsked:
		var d protocol.QuestionAskedData
		decodeInto(t, raw, &d)
		c.texts[d.QuestionID] = d.Text
		c.openID = d.QuestionID
	case protocol.TypeVotes:
		var d protocol.VotesData
		decodeInto(t, raw, &d)
		c.history.Questions[d.Asker] = append(c.history.Questions[d.Asker],
			questionEvent{Text: c.texts[d.QuestionID], Tally: d.Tally})
	case protocol.TypeGuessMade:
		var d protocol.GuessMadeData
		decodeInto(t, raw, &d)
		c.texts[d.GuessID] = d.Guess
		c.openID = d.GuessID
	case protocol.TypeGuessResult:
		var d protocol.GuessResultData
		decodeInto(t, raw, &d)
		c.history.Guesses[d.PlayerID] = append(c.history.Guesses[d.PlayerID],
			guessEvent{Guess: d.Guess, Correct: d.Correct, Tally: d.Tally})
		if d.PlayerID == c.id && d.Correct {
			c.revealed = true
			if d.Identity != c.identity {
				t.Fatalf("client %s was revealed %q, want %q", c.id, d.Identity, c.identity)
			}
		} else if d.Identity != "" {
			t.Fatalf("client %s received an identity in %s's guess_result", c.id, d.PlayerID)
		}
	case protocol.TypeTurn:
		var d protocol.TurnData
		decodeInto(t, raw, &d)
		c.lastTurn = d.PlayerID
	}
}

// TestEightClientsPlayAWholeGame is the issue's "done when": eight
// simulated clients play start, pick, ask, vote, guess and change turns
// until game_ended, every client can rebuild every player's history, and
// no client receives its own identity before its right guess.
func TestEightClientsPlayAWholeGame(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	const n = 8
	tb := seatPlayers(t, ctx, ts, n)
	started := startGame(t, ctx, tb)

	clients := make(map[string]*e2eClient, n)
	order := make([]string, n)
	for i, conn := range tb.conns {
		id := tb.ids[i]
		order[i] = id
		c := &e2eClient{
			conn:    conn,
			id:      id,
			history: &history{Questions: make(map[string][]questionEvent), Guesses: make(map[string][]guessEvent)},
			texts:   make(map[string]string),
		}
		clients[id] = c
		// A client learns its own identity from a neighbour's
		// game_started, to drive the game; the server never told it.
		for _, other := range started[(i+1)%n].Others {
			if other.PlayerID == id {
				c.identity = other.Identity
			}
		}
		if c.identity == "" {
			t.Fatalf("client %s's identity is missing from a neighbour's game_started", id)
		}
		// game_started must hide the recipient's own identity.
		for _, other := range started[i].Others {
			if other.PlayerID == id {
				t.Fatalf("client %s's game_started carries its own identity", id)
			}
		}
		if len(started[i].Others) != n-1 || len(started[i].Players) != n {
			t.Fatalf("client %s's game_started lists %d identities and %d players",
				id, len(started[i].Others), len(started[i].Players))
		}
	}

	everyone := func(wantType string) {
		for _, id := range order {
			clients[id].read(t, ctx, wantType)
		}
	}

	turn := started[0].Turn
	if turn != tb.ids[0] {
		t.Fatalf("the first turn is %s, want the first seat %s", turn, tb.ids[0])
	}

	// Each player asks one question on their first turn and guesses their
	// identity right on their second, so the game ends after two rounds.
	asked := make(map[string]bool)
	for steps := 0; ; steps++ {
		if steps > 2*n {
			t.Fatal("the game did not end after two rounds of turns")
		}
		actor := clients[turn]
		if !asked[actor.id] {
			asked[actor.id] = true
			sendMessage(t, ctx, actor.conn, protocol.TypeAsk,
				map[string]string{"text": "Is " + actor.id + " a scientist?"})
			everyone(protocol.TypeQuestionAsked)
			for i, id := range order {
				if id == actor.id {
					continue
				}
				sendMessage(t, ctx, clients[id].conn, protocol.TypeVote, map[string]string{
					"question_id": clients[id].openID,
					"vote":        []string{"yes", "no", "not_sure"}[i%3],
				})
			}
			everyone(protocol.TypeVotes)
		} else {
			sendMessage(t, ctx, actor.conn, protocol.TypeGuess,
				map[string]string{"name": actor.identity})
			everyone(protocol.TypeGuessMade)
			for _, id := range order {
				if id == actor.id {
					continue
				}
				sendMessage(t, ctx, clients[id].conn, protocol.TypeVote, map[string]string{
					"guess_id": clients[id].openID,
					"vote":     "yes",
				})
			}
			everyone(protocol.TypeGuessResult)
			if allRevealed(clients) {
				everyone(protocol.TypeGameEnded)
				break
			}
		}
		everyone(protocol.TypeTurn)
		turn = clients[order[0]].lastTurn
	}

	// Every client rebuilt the same history: one question and one right
	// guess per player.
	first := clients[order[0]].history
	for _, id := range order {
		if qs := first.Questions[id]; len(qs) != 1 {
			t.Errorf("player %s has %d questions in the history, want 1", id, len(qs))
		}
		gs := first.Guesses[id]
		if len(gs) != 1 || !gs[0].Correct {
			t.Errorf("player %s's guesses = %+v, want one right guess", id, gs)
		}
		if h := clients[id].history; !reflect.DeepEqual(h, first) {
			t.Errorf("client %s rebuilt a different history:\n%+v\nwant\n%+v", id, h, first)
		}
		if !clients[id].revealed {
			t.Errorf("client %s never had its identity revealed", id)
		}
	}
}

func allRevealed(clients map[string]*e2eClient) bool {
	for _, c := range clients {
		if !c.revealed {
			return false
		}
	}
	return true
}
