// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package protocol

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// envelopeData encodes a message and returns its decoded envelope fields,
// checking v and type on the way.
func envelopeData(t *testing.T, m Message, wantType string) map[string]json.RawMessage {
	t.Helper()
	raw, err := Encode(m)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	var env struct {
		V    int                        `json:"v"`
		Type string                     `json:"type"`
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("encoded message is not valid JSON: %v", err)
	}
	if env.V != ProtocolVersion {
		t.Errorf("v = %d, want %d", env.V, ProtocolVersion)
	}
	if env.Type != wantType {
		t.Errorf("type = %q, want %q", env.Type, wantType)
	}
	return env.Data
}

func wantFields(t *testing.T, data map[string]json.RawMessage, fields ...string) {
	t.Helper()
	for _, f := range fields {
		if _, ok := data[f]; !ok {
			t.Errorf("data is missing field %q", f)
		}
	}
}

func TestGameServerMessagesCarryTheEnvelope(t *testing.T) {
	data := envelopeData(t, NewPickFor("p2"), TypePickFor)
	wantFields(t, data, "player_id")

	data = envelopeData(t, NewGameStarted(GameStartedData{
		Players: []GamePlayer{{PlayerID: "p1", Name: "Ana"}},
		Others:  []OtherIdentity{{PlayerID: "p1", Name: "Ana", Identity: "Ada Lovelace"}},
		Turn:    "p1",
	}), TypeGameStarted)
	wantFields(t, data, "players", "others", "turn")

	data = envelopeData(t, NewQuestionAsked(QuestionAskedData{
		QuestionID: "q1", Asker: "p1", Text: "Am I real?",
	}), TypeQuestionAsked)
	wantFields(t, data, "question_id", "asker", "text")

	data = envelopeData(t, NewVotes(VotesData{
		QuestionID: "q1", Asker: "p1", Tally: QuestionTally{Yes: 2, NotSure: 1},
	}), TypeVotes)
	wantFields(t, data, "question_id", "asker", "tally")
	var tally QuestionTally
	if err := json.Unmarshal(data["tally"], &tally); err != nil {
		t.Fatalf("tally does not decode: %v", err)
	}
	if tally.Yes != 2 || tally.No != 0 || tally.NotSure != 1 {
		t.Errorf("tally = %+v, want yes 2, no 0, not_sure 1", tally)
	}

	data = envelopeData(t, NewGuessMade(GuessMadeData{
		GuessID: "g1", PlayerID: "p1", Guess: "Ada Lovelace",
	}), TypeGuessMade)
	wantFields(t, data, "guess_id", "player_id", "guess")

	data = envelopeData(t, NewTurn("p3"), TypeTurn)
	wantFields(t, data, "player_id")

	data = envelopeData(t, NewGameEnded(GameEndedData{Reason: EndAllGuessed}), TypeGameEnded)
	wantFields(t, data, "reason")
}

func TestGuessResultCarriesIdentityOnlyWhenSet(t *testing.T) {
	data := envelopeData(t, NewGuessResult(GuessResultData{
		PlayerID: "p1", Guess: "Ada Lovelace", Correct: true,
		Tally: GuessTally{Yes: 2}, Identity: "Ada Lovelace",
	}), TypeGuessResult)
	wantFields(t, data, "player_id", "guess", "correct", "tally", "identity")

	data = envelopeData(t, NewGuessResult(GuessResultData{
		PlayerID: "p1", Guess: "Ada Lovelace", Correct: false, Tally: GuessTally{No: 2},
	}), TypeGuessResult)
	if _, ok := data["identity"]; ok {
		t.Error("a guess_result without an identity carries an identity field")
	}
}

func TestGameEndedNamesThePlayerOnlyWhenSet(t *testing.T) {
	data := envelopeData(t, NewGameEnded(GameEndedData{Reason: EndPlayerLeft, PlayerID: "p2"}), TypeGameEnded)
	wantFields(t, data, "reason", "player_id")

	data = envelopeData(t, NewGameEnded(GameEndedData{Reason: EndAllGuessed}), TypeGameEnded)
	if _, ok := data["player_id"]; ok {
		t.Error("an all_guessed game_ended names a player")
	}
}

func TestGameStartedSendsEmptyArraysNotNull(t *testing.T) {
	raw, err := Encode(NewGameStarted(GameStartedData{Turn: "p1"}))
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if strings.Contains(string(raw), "null") {
		t.Errorf("game_started with no lists encodes null: %s", raw)
	}
}

func TestDecodePickIdentity(t *testing.T) {
	d, err := DecodePickIdentity(json.RawMessage(`{"identity": "  Ada Lovelace "}`))
	if err != nil {
		t.Fatalf("DecodePickIdentity: %v", err)
	}
	if d.Identity != "Ada Lovelace" {
		t.Errorf("identity = %q, want it trimmed to %q", d.Identity, "Ada Lovelace")
	}

	_, err = DecodePickIdentity(json.RawMessage(`{}`))
	wantBadMessage(t, err, "missing identity")
	_, err = DecodePickIdentity(json.RawMessage(`{"identity": "  "}`))
	wantBadMessage(t, err, "empty identity")
	long := strings.Repeat("x", MaxIdentityLen+1)
	_, err = DecodePickIdentity(json.RawMessage(`{"identity": "` + long + `"}`))
	wantBadMessage(t, err, "overlong identity")
	_, err = DecodePickIdentity(json.RawMessage(`{"identity": 7}`))
	wantBadMessage(t, err, "wrongly typed identity")
}

func TestDecodeAsk(t *testing.T) {
	d, err := DecodeAsk(json.RawMessage(`{"text": "Am I alive?"}`))
	if err != nil {
		t.Fatalf("DecodeAsk: %v", err)
	}
	if d.Text != "Am I alive?" {
		t.Errorf("text = %q", d.Text)
	}

	_, err = DecodeAsk(json.RawMessage(`{}`))
	wantBadMessage(t, err, "missing text")
	long := strings.Repeat("x", MaxQuestionLen+1)
	_, err = DecodeAsk(json.RawMessage(`{"text": "` + long + `"}`))
	wantBadMessage(t, err, "overlong text")

	exact := strings.Repeat("x", MaxQuestionLen)
	if _, err := DecodeAsk(json.RawMessage(`{"text": "` + exact + `"}`)); err != nil {
		t.Errorf("a text of exactly %d code points is rejected: %v", MaxQuestionLen, err)
	}
}

func TestDecodeGuess(t *testing.T) {
	d, err := DecodeGuess(json.RawMessage(`{"name": "Ada Lovelace"}`))
	if err != nil {
		t.Fatalf("DecodeGuess: %v", err)
	}
	if d.Name != "Ada Lovelace" {
		t.Errorf("name = %q", d.Name)
	}

	_, err = DecodeGuess(json.RawMessage(`{"name": ""}`))
	wantBadMessage(t, err, "empty name")
	long := strings.Repeat("x", MaxGuessLen+1)
	_, err = DecodeGuess(json.RawMessage(`{"name": "` + long + `"}`))
	wantBadMessage(t, err, "overlong name")
}

func TestDecodeVote(t *testing.T) {
	d, err := DecodeVote(json.RawMessage(`{"question_id": "q1", "vote": "not_sure"}`))
	if err != nil {
		t.Fatalf("DecodeVote on a question: %v", err)
	}
	if d.QuestionID != "q1" || d.GuessID != "" || d.Vote != VoteNotSure {
		t.Errorf("vote = %+v", d)
	}

	d, err = DecodeVote(json.RawMessage(`{"guess_id": "g1", "vote": "yes"}`))
	if err != nil {
		t.Fatalf("DecodeVote on a guess: %v", err)
	}
	if d.GuessID != "g1" || d.QuestionID != "" || d.Vote != VoteYes {
		t.Errorf("vote = %+v", d)
	}
}

func TestDecodeVoteNeedsExactlyOneTarget(t *testing.T) {
	for name, raw := range map[string]string{
		"both":    `{"question_id": "q1", "guess_id": "g1", "vote": "yes"}`,
		"neither": `{"vote": "yes"}`,
	} {
		_, err := DecodeVote(json.RawMessage(raw))
		var de *DecodeError
		if !errors.As(err, &de) {
			t.Fatalf("%s: err = %v, want a *DecodeError", name, err)
		}
		if de.Code != CodeBadVote {
			t.Errorf("%s: code = %q, want %q", name, de.Code, CodeBadVote)
		}
	}
}

func TestDecodeVoteRejectsUnknownVotes(t *testing.T) {
	_, err := DecodeVote(json.RawMessage(`{"question_id": "q1", "vote": "maybe"}`))
	wantBadMessage(t, err, "unknown vote")
	_, err = DecodeVote(json.RawMessage(`{"question_id": "q1"}`))
	wantBadMessage(t, err, "missing vote")
}
