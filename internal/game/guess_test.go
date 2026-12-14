// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package game

import (
	"testing"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
)

// guessVote builds a vote on a guess.
func guessVote(id, vote string) protocol.VoteData {
	return protocol.VoteData{GuessID: id, Vote: vote}
}

// makeGuess guesses on the current player's turn and returns the guess id.
func makeGuess(t *testing.T, g *Game, guesser, name string) string {
	t.Helper()
	outs, err := g.Guess(guesser, name)
	if err != nil {
		t.Fatalf("Guess(%s): %v", guesser, err)
	}
	if len(outs) != 1 || outs[0].To != "" {
		t.Fatalf("Guess sent %d messages, want one broadcast", len(outs))
	}
	var d protocol.GuessMadeData
	decodeData(t, outs[0].Msg, protocol.TypeGuessMade, &d)
	if d.PlayerID != guesser || d.Guess != name {
		t.Fatalf("guess_made = %+v", d)
	}
	return d.GuessID
}

// voteOnGuess casts the given votes and returns the outgoings of the vote
// that resolved the guess.
func voteOnGuess(t *testing.T, g *Game, gid string, votes map[string]string) []Outgoing {
	t.Helper()
	var last []Outgoing
	for voter, vote := range votes {
		outs, err := g.Vote(voter, guessVote(gid, vote))
		if err != nil {
			t.Fatalf("Vote(%s): %v", voter, err)
		}
		if len(outs) > 0 {
			last = outs
		}
	}
	if last == nil {
		t.Fatal("the guess never resolved")
	}
	return last
}

// guessResults collects the guess_result payloads of a resolution by
// recipient; a broadcast lands under "".
func guessResults(t *testing.T, outs []Outgoing) map[string]protocol.GuessResultData {
	t.Helper()
	results := make(map[string]protocol.GuessResultData)
	for _, o := range outs {
		if o.Msg.Type != protocol.TypeGuessResult {
			continue
		}
		var d protocol.GuessResultData
		decodeData(t, o.Msg, protocol.TypeGuessResult, &d)
		results[o.To] = d
	}
	return results
}

func TestARightGuessRevealsTheIdentityToTheGuesserOnly(t *testing.T) {
	g := startPlaying(t, 3, 2)
	identity := g.byID["p1"].identity
	gid := makeGuess(t, g, "p1", identity)
	outs := voteOnGuess(t, g, gid, map[string]string{"p2": "yes", "p3": "yes"})

	results := guessResults(t, outs)
	if len(results) != 3 {
		t.Fatalf("%d guess_result messages, want one per player", len(results))
	}
	for to, d := range results {
		if !d.Correct {
			t.Errorf("%s's guess_result says wrong, want right", to)
		}
		if d.Tally != (protocol.GuessTally{Yes: 2}) {
			t.Errorf("tally = %+v, want yes 2", d.Tally)
		}
		if to == "p1" {
			if d.Identity != identity {
				t.Errorf("the guesser's copy carries identity %q, want %q", d.Identity, identity)
			}
		} else if d.Identity != "" {
			t.Errorf("%s's copy carries the guesser's identity", to)
		}
	}
	if !g.byID["p1"].guessedRight {
		t.Error("the guesser is not marked as having guessed right")
	}
}

func TestAWrongGuessPassesTheTurn(t *testing.T) {
	g := startPlaying(t, 3, 2)
	gid := makeGuess(t, g, "p1", "Nobody")
	outs := voteOnGuess(t, g, gid, map[string]string{"p2": "no", "p3": "no"})

	results := guessResults(t, outs)
	d, ok := results[""]
	if !ok || len(results) != 1 {
		t.Fatalf("a wrong guess_result should be one broadcast, got %v", results)
	}
	if d.Correct {
		t.Error("the guess counts as right, want wrong")
	}
	var turn protocol.TurnData
	decodeData(t, outs[len(outs)-1].Msg, protocol.TypeTurn, &turn)
	if turn.PlayerID != "p2" {
		t.Errorf("turn passed to %s, want p2", turn.PlayerID)
	}
	if g.byID["p1"].guessedRight {
		t.Error("a wrong guess marked the guesser as right")
	}
}

func TestATieIsAWrongGuess(t *testing.T) {
	g := startPlaying(t, 3, 2)
	gid := makeGuess(t, g, "p1", "Somebody")
	outs := voteOnGuess(t, g, gid, map[string]string{"p2": "yes", "p3": "no"})
	d := guessResults(t, outs)[""]
	if d.Correct {
		t.Error("a tie counts as right, want wrong")
	}
	if d.Tally != (protocol.GuessTally{Yes: 1, No: 1}) {
		t.Errorf("tally = %+v", d.Tally)
	}
}

func TestNotSureIsNoVoteOnAGuess(t *testing.T) {
	g := startPlaying(t, 3, 2)
	gid := makeGuess(t, g, "p1", "Somebody")
	_, err := g.Vote("p2", guessVote(gid, "not_sure"))
	wantRuleError(t, err, protocol.CodeBadVote, "not_sure on a guess")
	if len(g.round.votes) != 0 {
		t.Error("the rejected vote changed the tally")
	}
}

func TestAPlayerWhoGuessedRightKeepsVotingAndTakesNoTurns(t *testing.T) {
	g := startPlaying(t, 3, 2)
	gid := makeGuess(t, g, "p1", g.byID["p1"].identity)
	voteOnGuess(t, g, gid, map[string]string{"p2": "yes", "p3": "yes"})

	// p2's turn; p1, though done, still votes on the question.
	qid := askQuestion(t, g, "p2", "Am I alive?")
	if _, err := g.Vote("p1", questionVote(qid, "yes")); err != nil {
		t.Fatalf("a player who guessed right cannot vote: %v", err)
	}
	outs, err := g.Vote("p3", questionVote(qid, "yes"))
	if err != nil {
		t.Fatalf("Vote(p3): %v", err)
	}
	var turn protocol.TurnData
	decodeData(t, outs[len(outs)-1].Msg, protocol.TypeTurn, &turn)
	if turn.PlayerID != "p3" {
		t.Errorf("turn passed to %s, want p3 (p1 guessed right)", turn.PlayerID)
	}

	_, err = g.Ask("p1", "Am I still playing?")
	wantRuleError(t, err, protocol.CodeNotYourTurn, "ask after guessing right")
}

func TestAGuessWithOneVoterIsJudgedByThatVote(t *testing.T) {
	g := startPlaying(t, 2, 5)
	identity := g.byID["p1"].identity
	gid := makeGuess(t, g, "p1", identity)
	outs := voteOnGuess(t, g, gid, map[string]string{"p2": "yes"})
	results := guessResults(t, outs)
	if d := results["p1"]; !d.Correct || d.Identity != identity {
		t.Errorf("guesser's result = %+v, want a right guess revealing %q", d, identity)
	}
}
