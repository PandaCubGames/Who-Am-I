// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package game

import (
	"testing"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
)

// wantGameEnded checks that outs end with a game_ended carrying the reason
// and player.
func wantGameEnded(t *testing.T, outs []Outgoing, reason, playerID string) {
	t.Helper()
	if len(outs) == 0 {
		t.Fatal("no messages, want game_ended")
	}
	last := outs[len(outs)-1]
	var d protocol.GameEndedData
	decodeData(t, last.Msg, protocol.TypeGameEnded, &d)
	if d.Reason != reason || d.PlayerID != playerID {
		t.Errorf("game_ended = %+v, want reason %q player %q", d, reason, playerID)
	}
}

func TestTheGameEndsWhenEveryoneGuessedRight(t *testing.T) {
	g := startPlaying(t, 2, 5)
	gid := makeGuess(t, g, "p1", g.byID["p1"].identity)
	voteOnGuess(t, g, gid, map[string]string{"p2": "yes"})

	gid = makeGuess(t, g, "p2", g.byID["p2"].identity)
	outs := voteOnGuess(t, g, gid, map[string]string{"p1": "yes"})
	wantGameEnded(t, outs, protocol.EndAllGuessed, "")
	if !g.Done() {
		t.Error("the game is not done after the last right guess")
	}

	_, err := g.Ask("p1", "Am I done?")
	wantRuleError(t, err, protocol.CodeNoGame, "ask after the end")
	_, err = g.Vote("p1", questionVote("q9", "yes"))
	wantRuleError(t, err, protocol.CodeNoGame, "vote after the end")
	_, err = g.Guess("p1", "Somebody")
	wantRuleError(t, err, protocol.CodeNoGame, "guess after the end")
	_, err = g.Pick("p1", "Somebody")
	wantRuleError(t, err, protocol.CodeNoGame, "pick after the end")
}

func TestTheGameGoesOnWithoutADisconnectedPlayer(t *testing.T) {
	g := startPlaying(t, 4, 3)
	outs := g.Disconnect("p3")
	for _, o := range outs {
		if o.Msg.Type == protocol.TypeGameEnded {
			t.Fatal("a disconnect in a four-player game ended it")
		}
	}

	// p1 asks; only p2 and p4 are waited for.
	qid := askQuestion(t, g, "p1", "Am I alive?")
	if _, err := g.Vote("p2", questionVote(qid, "yes")); err != nil {
		t.Fatalf("Vote(p2): %v", err)
	}
	outs, err := g.Vote("p4", questionVote(qid, "no"))
	if err != nil {
		t.Fatalf("Vote(p4): %v", err)
	}
	if len(outs) != 2 {
		t.Fatalf("the question did not resolve without the disconnected voter")
	}
	var votes protocol.VotesData
	decodeData(t, outs[0].Msg, protocol.TypeVotes, &votes)
	if votes.Tally != (protocol.QuestionTally{Yes: 1, No: 1}) {
		t.Errorf("tally = %+v", votes.Tally)
	}
	// The turn skips the disconnected p3.
	var turn protocol.TurnData
	decodeData(t, outs[1].Msg, protocol.TypeTurn, &turn)
	if turn.PlayerID != "p2" {
		t.Errorf("turn passed to %s, want p2", turn.PlayerID)
	}
	qid = askQuestion(t, g, "p2", "Am I real?")
	if _, err := g.Vote("p1", questionVote(qid, "yes")); err != nil {
		t.Fatalf("Vote(p1): %v", err)
	}
	outs, err = g.Vote("p4", questionVote(qid, "yes"))
	if err != nil {
		t.Fatalf("Vote(p4): %v", err)
	}
	decodeData(t, outs[1].Msg, protocol.TypeTurn, &turn)
	if turn.PlayerID != "p4" {
		t.Errorf("after p2 the turn went to %s, want p4 (p3 is disconnected)", turn.PlayerID)
	}
}

func TestTheLastMissingVoterDisconnects(t *testing.T) {
	g := startPlaying(t, 4, 3)
	qid := askQuestion(t, g, "p1", "Am I alive?")
	if _, err := g.Vote("p2", questionVote(qid, "yes")); err != nil {
		t.Fatalf("Vote(p2): %v", err)
	}
	if _, err := g.Vote("p3", questionVote(qid, "yes")); err != nil {
		t.Fatalf("Vote(p3): %v", err)
	}
	outs := g.Disconnect("p4")
	if len(outs) < 2 {
		t.Fatalf("the vote did not resolve when its last voter disconnected")
	}
	var votes protocol.VotesData
	decodeData(t, outs[0].Msg, protocol.TypeVotes, &votes)
	if votes.Tally != (protocol.QuestionTally{Yes: 2}) {
		t.Errorf("tally = %+v, want the two votes cast", votes.Tally)
	}
}

func TestAVoteAlreadyCastKeepsCountingAfterADisconnect(t *testing.T) {
	g := startPlaying(t, 4, 3)
	qid := askQuestion(t, g, "p1", "Am I alive?")
	if _, err := g.Vote("p2", questionVote(qid, "no")); err != nil {
		t.Fatalf("Vote(p2): %v", err)
	}
	g.Disconnect("p2")
	if _, err := g.Vote("p3", questionVote(qid, "yes")); err != nil {
		t.Fatalf("Vote(p3): %v", err)
	}
	outs, err := g.Vote("p4", questionVote(qid, "yes"))
	if err != nil {
		t.Fatalf("Vote(p4): %v", err)
	}
	var votes protocol.VotesData
	decodeData(t, outs[0].Msg, protocol.TypeVotes, &votes)
	if votes.Tally != (protocol.QuestionTally{Yes: 2, No: 1}) {
		t.Errorf("tally = %+v, want the disconnected p2's no still counted", votes.Tally)
	}
}

func TestTheCurrentPlayerDisconnectingPassesTheTurn(t *testing.T) {
	g := startPlaying(t, 3, 2)
	outs := g.Disconnect("p1")
	if len(outs) != 1 {
		t.Fatalf("Disconnect sent %d messages, want one turn", len(outs))
	}
	var turn protocol.TurnData
	decodeData(t, outs[0].Msg, protocol.TypeTurn, &turn)
	if turn.PlayerID != "p2" {
		t.Errorf("turn passed to %s, want p2", turn.PlayerID)
	}
}

func TestTooFewConnectedPlayersEndTheGame(t *testing.T) {
	g := startPlaying(t, 3, 2)
	g.Disconnect("p3")
	outs := g.Disconnect("p2")
	wantGameEnded(t, outs, protocol.EndPlayerLeft, "p2")
	if !g.Done() {
		t.Error("the game is not done")
	}
}

func TestADisconnectedPlayerDoesNotHoldTheGameOpen(t *testing.T) {
	g := startPlaying(t, 3, 2)
	gid := makeGuess(t, g, "p1", g.byID["p1"].identity)
	voteOnGuess(t, g, gid, map[string]string{"p2": "yes", "p3": "yes"})

	// p3 never guesses and disconnects; p2 guessing right should end it.
	g.Disconnect("p3")
	gid = makeGuess(t, g, "p2", g.byID["p2"].identity)
	outs, err := g.Vote("p1", guessVote(gid, "yes"))
	if err != nil {
		t.Fatalf("Vote(p1): %v", err)
	}
	wantGameEnded(t, outs, protocol.EndAllGuessed, "")
}

func TestTheLastGuessingPlayerDisconnectingEndsTheGame(t *testing.T) {
	g := startPlaying(t, 4, 3)
	for _, guesser := range []string{"p1", "p2", "p3"} {
		gid := makeGuess(t, g, guesser, g.byID[guesser].identity)
		votes := make(map[string]string)
		for _, p := range g.players {
			if p.id != guesser {
				votes[p.id] = "yes"
			}
		}
		voteOnGuess(t, g, gid, votes)
	}
	// Only p4 is still guessing; their disconnect ends the game.
	outs := g.Disconnect("p4")
	wantGameEnded(t, outs, protocol.EndAllGuessed, "")
}

func TestAPickerDisconnectingBeforePicking(t *testing.T) {
	for n := 3; n <= 8; n++ {
		for seed := int64(0); seed < 20; seed++ {
			g, targets := startPicking(t, n, seed)
			// The player who picks for p1 disconnects before picking.
			var dropped string
			for picker, target := range targets {
				if target == "p1" {
					dropped = picker
					break
				}
			}
			outs := g.Disconnect(dropped)
			var reassigned string
			for _, o := range outs {
				if o.Msg.Type != protocol.TypePickFor {
					continue
				}
				var d protocol.PickForData
				decodeData(t, o.Msg, protocol.TypePickFor, &d)
				if d.PlayerID != "p1" {
					t.Fatalf("n=%d seed=%d: the new pick_for names %s, want p1", n, seed, d.PlayerID)
				}
				reassigned = o.To
			}
			if reassigned == "" {
				t.Fatalf("n=%d seed=%d: nobody was reassigned p1's identity", n, seed)
			}
			if want := targets[dropped+""]; want != "p1" {
				t.Fatalf("test bug: dropped %s does not pick for p1 (%v)", dropped, want)
			}
			// Everyone still picking finishes, and the game starts without
			// the dropped player.
			for picker := range targets {
				if picker == dropped {
					continue
				}
				target := targets[picker]
				if picker == reassigned {
					target = "p1"
				}
				if _, err := g.Pick(picker, "identity-of-"+target); err != nil {
					t.Fatalf("n=%d seed=%d: Pick(%s): %v", n, seed, picker, err)
				}
			}
			if g.phase != playing {
				t.Fatalf("n=%d seed=%d: the game did not start after the remaining picks", n, seed)
			}
			if g.byID[dropped].identity != "" {
				t.Fatalf("n=%d seed=%d: the dropped player got an identity", n, seed)
			}
			for _, p := range g.players {
				if p.connected && p.identity == "" {
					t.Fatalf("n=%d seed=%d: connected player %s has no identity", n, seed, p.id)
				}
			}
		}
	}
}

func TestAPickerDisconnectingAfterPicking(t *testing.T) {
	g, targets := startPicking(t, 4, 6)
	// The player who picks for p1 picks first, then disconnects: the pick
	// stays and nobody is reassigned.
	var dropped string
	for picker, target := range targets {
		if target == "p1" {
			dropped = picker
			break
		}
	}
	if _, err := g.Pick(dropped, "kept-identity"); err != nil {
		t.Fatalf("Pick(%s): %v", dropped, err)
	}
	outs := g.Disconnect(dropped)
	for _, o := range outs {
		if o.Msg.Type == protocol.TypePickFor {
			t.Error("a pick that was already in was reassigned")
		}
	}
	for picker, target := range targets {
		if picker == dropped || target == dropped {
			continue
		}
		if _, err := g.Pick(picker, "identity-of-"+target); err != nil {
			t.Fatalf("Pick(%s): %v", picker, err)
		}
	}
	if g.phase != playing {
		t.Fatal("the game did not start; the dropped pick-for obligation was not dropped")
	}
	if g.byID["p1"].identity != "kept-identity" {
		t.Errorf("p1's identity = %q, want the kept pick", g.byID["p1"].identity)
	}
}

func TestDisconnectDuringPickingWithTwoPlayersEndsTheGame(t *testing.T) {
	g, _ := startPicking(t, 2, 5)
	outs := g.Disconnect("p2")
	wantGameEnded(t, outs, protocol.EndPlayerLeft, "p2")
}

func TestDisconnectIsIdempotentAndIgnoresStrangers(t *testing.T) {
	g := startPlaying(t, 3, 2)
	if outs := g.Disconnect("p9"); outs != nil {
		t.Error("a stranger's disconnect produced messages")
	}
	g.Disconnect("p3")
	if outs := g.Disconnect("p3"); outs != nil {
		t.Error("a second disconnect of the same player produced messages")
	}
}
