// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package protocol

import (
	"encoding/json"
)

// The game message types: five the client sends, eight the server answers
// or broadcasts with.
const (
	TypeStartGame     = "start_game"
	TypePickIdentity  = "pick_identity"
	TypeAsk           = "ask"
	TypeVote          = "vote"
	TypeGuess         = "guess"
	TypePickFor       = "pick_for"
	TypeGameStarted   = "game_started"
	TypeQuestionAsked = "question_asked"
	TypeVotes         = "votes"
	TypeGuessMade     = "guess_made"
	TypeGuessResult   = "guess_result"
	TypeTurn          = "turn"
	TypeGameEnded     = "game_ended"
)

// Field limits for the game messages, in Unicode code points after
// trimming spaces.
const (
	MaxIdentityLen = 100
	MaxQuestionLen = 200
	MaxGuessLen    = 100
)

// The votes a player can cast. On a question all three are allowed; on a
// guess only yes and no are.
const (
	VoteYes     = "yes"
	VoteNo      = "no"
	VoteNotSure = "not_sure"
)

// The reasons a game_ended message can carry.
const (
	EndAllGuessed = "all_guessed"
	EndPlayerLeft = "player_left"
)

// PickIdentityData is the payload of a client's pick_identity message,
// already trimmed and checked by DecodePickIdentity.
type PickIdentityData struct {
	Identity string
}

// AskData is the payload of a client's ask message, already trimmed and
// checked by DecodeAsk.
type AskData struct {
	Text string
}

// VoteData is the payload of a client's vote message, already checked by
// DecodeVote: exactly one of QuestionID and GuessID is set.
type VoteData struct {
	QuestionID string
	GuessID    string
	Vote       string
}

// GuessData is the payload of a client's guess message, already trimmed
// and checked by DecodeGuess.
type GuessData struct {
	Name string
}

// PickForData is the payload of a pick_for message, telling one player
// which other player they pick an identity for.
type PickForData struct {
	PlayerID string `json:"player_id"`
}

// GamePlayer is one player in a game_started roster, in seat order.
type GamePlayer struct {
	PlayerID string `json:"player_id"`
	Name     string `json:"name"`
}

// OtherIdentity is one other player's identity in a game_started message.
// The recipient's own identity never appears.
type OtherIdentity struct {
	PlayerID string `json:"player_id"`
	Name     string `json:"name"`
	Identity string `json:"identity"`
}

// GameStartedData is the payload of a game_started message, built per
// player: Others carries every identity the recipient may see and leaves
// out their own. Turn names the player whose turn is first.
type GameStartedData struct {
	Players []GamePlayer    `json:"players"`
	Others  []OtherIdentity `json:"others"`
	Turn    string          `json:"turn"`
}

// QuestionAskedData is the payload of a question_asked broadcast.
type QuestionAskedData struct {
	QuestionID string `json:"question_id"`
	Asker      string `json:"asker"`
	Text       string `json:"text"`
}

// QuestionTally counts the votes on a question.
type QuestionTally struct {
	Yes     int `json:"yes"`
	No      int `json:"no"`
	NotSure int `json:"not_sure"`
}

// VotesData is the payload of a votes broadcast: the tally of a question
// once every vote still needed is in.
type VotesData struct {
	QuestionID string        `json:"question_id"`
	Asker      string        `json:"asker"`
	Tally      QuestionTally `json:"tally"`
}

// GuessMadeData is the payload of a guess_made broadcast.
type GuessMadeData struct {
	GuessID  string `json:"guess_id"`
	PlayerID string `json:"player_id"`
	Guess    string `json:"guess"`
}

// GuessTally counts the yes and no votes on a guess.
type GuessTally struct {
	Yes int `json:"yes"`
	No  int `json:"no"`
}

// GuessResultData is the payload of a guess_result broadcast. Identity is
// set only on the copy the guesser receives, and only when the guess was
// judged right.
type GuessResultData struct {
	PlayerID string     `json:"player_id"`
	Guess    string     `json:"guess"`
	Correct  bool       `json:"correct"`
	Tally    GuessTally `json:"tally"`
	Identity string     `json:"identity,omitempty"`
}

// TurnData is the payload of a turn broadcast naming whose turn it is.
type TurnData struct {
	PlayerID string `json:"player_id"`
}

// GameEndedData is the payload of a game_ended broadcast. PlayerID names
// the player whose disconnect ended the game and is empty for
// all_guessed.
type GameEndedData struct {
	Reason   string `json:"reason"`
	PlayerID string `json:"player_id,omitempty"`
}

// NewPickFor builds the pick_for message for one player.
func NewPickFor(playerID string) Message {
	return mustMessage(TypePickFor, PickForData{PlayerID: playerID})
}

// NewGameStarted builds one player's game_started message. A nil Others
// is sent as an empty array.
func NewGameStarted(data GameStartedData) Message {
	if data.Players == nil {
		data.Players = []GamePlayer{}
	}
	if data.Others == nil {
		data.Others = []OtherIdentity{}
	}
	return mustMessage(TypeGameStarted, data)
}

// NewQuestionAsked builds a question_asked broadcast.
func NewQuestionAsked(data QuestionAskedData) Message {
	return mustMessage(TypeQuestionAsked, data)
}

// NewVotes builds a votes broadcast.
func NewVotes(data VotesData) Message {
	return mustMessage(TypeVotes, data)
}

// NewGuessMade builds a guess_made broadcast.
func NewGuessMade(data GuessMadeData) Message {
	return mustMessage(TypeGuessMade, data)
}

// NewGuessResult builds a guess_result message.
func NewGuessResult(data GuessResultData) Message {
	return mustMessage(TypeGuessResult, data)
}

// NewTurn builds a turn broadcast.
func NewTurn(playerID string) Message {
	return mustMessage(TypeTurn, TurnData{PlayerID: playerID})
}

// NewGameEnded builds a game_ended broadcast.
func NewGameEnded(data GameEndedData) Message {
	return mustMessage(TypeGameEnded, data)
}

type wirePickIdentity struct {
	Identity string `json:"identity"`
}

type wireAsk struct {
	Text string `json:"text"`
}

type wireVote struct {
	QuestionID string `json:"question_id"`
	GuessID    string `json:"guess_id"`
	Vote       string `json:"vote"`
}

type wireGuess struct {
	Name string `json:"name"`
}

// DecodePickIdentity parses and checks a pick_identity payload. A missing,
// empty or overlong identity returns a *DecodeError with CodeBadMessage.
func DecodePickIdentity(data json.RawMessage) (PickIdentityData, error) {
	var w wirePickIdentity
	if err := json.Unmarshal(data, &w); err != nil {
		return PickIdentityData{}, &DecodeError{Code: CodeBadMessage, Reason: "pick_identity: data is not shaped right"}
	}
	identity, err := checkField("identity", w.Identity, MaxIdentityLen)
	if err != nil {
		return PickIdentityData{}, err
	}
	return PickIdentityData{Identity: identity}, nil
}

// DecodeAsk parses and checks an ask payload. A missing, empty or overlong
// text returns a *DecodeError with CodeBadMessage.
func DecodeAsk(data json.RawMessage) (AskData, error) {
	var w wireAsk
	if err := json.Unmarshal(data, &w); err != nil {
		return AskData{}, &DecodeError{Code: CodeBadMessage, Reason: "ask: data is not shaped right"}
	}
	text, err := checkField("text", w.Text, MaxQuestionLen)
	if err != nil {
		return AskData{}, err
	}
	return AskData{Text: text}, nil
}

// DecodeVote parses and checks a vote payload. It must carry exactly one
// of question_id and guess_id, or it returns a *DecodeError with
// CodeBadVote; a vote other than yes, no or not_sure returns one with
// CodeBadMessage. Whether not_sure is allowed depends on what the vote
// answers, so the game rules decide that.
func DecodeVote(data json.RawMessage) (VoteData, error) {
	var w wireVote
	if err := json.Unmarshal(data, &w); err != nil {
		return VoteData{}, &DecodeError{Code: CodeBadMessage, Reason: "vote: data is not shaped right"}
	}
	if (w.QuestionID == "") == (w.GuessID == "") {
		return VoteData{}, &DecodeError{Code: CodeBadVote, Reason: "vote carries exactly one of question_id and guess_id"}
	}
	switch w.Vote {
	case VoteYes, VoteNo, VoteNotSure:
	default:
		return VoteData{}, &DecodeError{Code: CodeBadMessage, Reason: "vote is not yes, no or not_sure"}
	}
	return VoteData{QuestionID: w.QuestionID, GuessID: w.GuessID, Vote: w.Vote}, nil
}

// DecodeGuess parses and checks a guess payload. A missing, empty or
// overlong name returns a *DecodeError with CodeBadMessage.
func DecodeGuess(data json.RawMessage) (GuessData, error) {
	var w wireGuess
	if err := json.Unmarshal(data, &w); err != nil {
		return GuessData{}, &DecodeError{Code: CodeBadMessage, Reason: "guess: data is not shaped right"}
	}
	name, err := checkField("name", w.Name, MaxGuessLen)
	if err != nil {
		return GuessData{}, err
	}
	return GuessData{Name: name}, nil
}
