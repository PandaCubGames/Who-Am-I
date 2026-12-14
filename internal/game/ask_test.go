// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package game

import (
	"testing"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
)

// playing starts an n-player game, plays the picking through and returns
// the game, whose first turn is p1's.
func startPlaying(t *testing.T, n int, seed int64) *Game {
	t.Helper()
	g, targets := startPicking(t, n, seed)
	pickAll(t, g, targets)
	if g.players[g.turn].id != "p1" {
		t.Fatalf("first turn is %s, want p1", g.players[g.turn].id)
	}
	return g
}

// questionVote builds a vote on a question.
func questionVote(id, vote string) protocol.VoteData {
	return protocol.VoteData{QuestionID: id, Vote: vote}
}

// askQuestion asks on the current player's turn and returns the question
// id from the broadcast.
func askQuestion(t *testing.T, g *Game, asker, text string) string {
	t.Helper()
	outs, err := g.Ask(asker, text)
	if err != nil {
		t.Fatalf("Ask(%s): %v", asker, err)
	}
	var d protocol.QuestionAskedData
	if len(outs) != 1 || outs[0].To != "" {
		t.Fatalf("Ask sent %d messages, want one broadcast", len(outs))
	}
	decodeData(t, outs[0].Msg, protocol.TypeQuestionAsked, &d)
	if d.Asker != asker || d.Text != text {
		t.Fatalf("question_asked = %+v", d)
	}
	return d.QuestionID
}

func TestFourPlayerQuestionTally(t *testing.T) {
	g := startPlaying(t, 4, 3)
	qid := askQuestion(t, g, "p1", "Am I a scientist?")

	for voter, vote := range map[string]string{"p2": "yes", "p3": "yes"} {
		outs, err := g.Vote(voter, questionVote(qid, vote))
		if err != nil {
			t.Fatalf("Vote(%s): %v", voter, err)
		}
		if len(outs) != 0 {
			t.Fatalf("the tally went out before every vote was in")
		}
	}
	outs, err := g.Vote("p4", questionVote(qid, "not_sure"))
	if err != nil {
		t.Fatalf("Vote(p4): %v", err)
	}
	if len(outs) != 2 {
		t.Fatalf("resolving sent %d messages, want votes and turn", len(outs))
	}
	var votes protocol.VotesData
	decodeData(t, outs[0].Msg, protocol.TypeVotes, &votes)
	if votes.QuestionID != qid || votes.Asker != "p1" {
		t.Errorf("votes = %+v", votes)
	}
	if votes.Tally != (protocol.QuestionTally{Yes: 2, No: 0, NotSure: 1}) {
		t.Errorf("tally = %+v, want yes 2, no 0, not_sure 1", votes.Tally)
	}
	var turn protocol.TurnData
	decodeData(t, outs[1].Msg, protocol.TypeTurn, &turn)
	if turn.PlayerID != "p2" {
		t.Errorf("turn passed to %s, want the next seat p2", turn.PlayerID)
	}
}

func TestAskingOutOfTurn(t *testing.T) {
	g := startPlaying(t, 3, 2)
	_, err := g.Ask("p2", "Am I alive?")
	wantRuleError(t, err, protocol.CodeNotYourTurn, "ask out of turn")
}

func TestAskingWhileVotesAreOpen(t *testing.T) {
	g := startPlaying(t, 3, 2)
	askQuestion(t, g, "p1", "Am I alive?")
	_, err := g.Ask("p1", "Am I dead?")
	wantRuleError(t, err, protocol.CodeNotYourTurn, "second ask in one turn")
}

func TestAskingDuringPicking(t *testing.T) {
	g, _ := startPicking(t, 3, 2)
	_, err := g.Ask("p1", "Am I alive?")
	wantRuleError(t, err, protocol.CodeNotYourTurn, "ask during picking")
}

func TestTheAskerCannotVote(t *testing.T) {
	g := startPlaying(t, 3, 2)
	qid := askQuestion(t, g, "p1", "Am I alive?")
	_, err := g.Vote("p1", questionVote(qid, "yes"))
	wantRuleError(t, err, protocol.CodeBadVote, "asker voting")
}

func TestDoubleVote(t *testing.T) {
	g := startPlaying(t, 3, 2)
	qid := askQuestion(t, g, "p1", "Am I alive?")
	if _, err := g.Vote("p2", questionVote(qid, "yes")); err != nil {
		t.Fatalf("first vote: %v", err)
	}
	_, err := g.Vote("p2", questionVote(qid, "no"))
	wantRuleError(t, err, protocol.CodeBadVote, "double vote")

	outs, err := g.Vote("p3", questionVote(qid, "no"))
	if err != nil {
		t.Fatalf("last vote: %v", err)
	}
	var votes protocol.VotesData
	decodeData(t, outs[0].Msg, protocol.TypeVotes, &votes)
	if votes.Tally != (protocol.QuestionTally{Yes: 1, No: 1}) {
		t.Errorf("tally = %+v, want only the first of p2's votes counted", votes.Tally)
	}
}

func TestVotesOnClosedQuestions(t *testing.T) {
	g := startPlaying(t, 3, 2)
	_, err := g.Vote("p2", questionVote("q9", "yes"))
	wantRuleError(t, err, protocol.CodeBadVote, "vote with nothing open")

	qid := askQuestion(t, g, "p1", "Am I alive?")
	_, err = g.Vote("p2", questionVote("q9", "yes"))
	wantRuleError(t, err, protocol.CodeBadVote, "vote on another question")

	if _, err := g.Vote("p2", questionVote(qid, "yes")); err != nil {
		t.Fatalf("vote: %v", err)
	}
	if _, err := g.Vote("p3", questionVote(qid, "yes")); err != nil {
		t.Fatalf("vote: %v", err)
	}
	_, err = g.Vote("p3", questionVote(qid, "yes"))
	wantRuleError(t, err, protocol.CodeBadVote, "vote after the question closed")
}

func TestTurnSkipsPlayersWhoGuessedRight(t *testing.T) {
	g := startPlaying(t, 3, 2)
	g.byID["p2"].guessedRight = true
	qid := askQuestion(t, g, "p1", "Am I alive?")
	var last []Outgoing
	for _, voter := range []string{"p2", "p3"} {
		outs, err := g.Vote(voter, questionVote(qid, "yes"))
		if err != nil {
			t.Fatalf("Vote(%s): %v", voter, err)
		}
		if len(outs) > 0 {
			last = outs
		}
	}
	var turn protocol.TurnData
	decodeData(t, last[1].Msg, protocol.TypeTurn, &turn)
	if turn.PlayerID != "p3" {
		t.Errorf("turn passed to %s, want p3 (p2 guessed right)", turn.PlayerID)
	}
}

func TestTurnsGoRoundInSeatOrder(t *testing.T) {
	g := startPlaying(t, 3, 2)
	for turn, asker := range []string{"p1", "p2", "p3", "p1"} {
		qid := askQuestion(t, g, asker, "Am I alive?")
		var last []Outgoing
		for _, p := range g.players {
			if p.id == asker {
				continue
			}
			outs, err := g.Vote(p.id, questionVote(qid, "yes"))
			if err != nil {
				t.Fatalf("turn %d: Vote(%s): %v", turn, p.id, err)
			}
			if len(outs) > 0 {
				last = outs
			}
		}
		var turnMsg protocol.TurnData
		decodeData(t, last[1].Msg, protocol.TypeTurn, &turnMsg)
		next := []string{"p2", "p3", "p1", "p2"}[turn]
		if turnMsg.PlayerID != next {
			t.Fatalf("after %s's question the turn went to %s, want %s", asker, turnMsg.PlayerID, next)
		}
	}
}
