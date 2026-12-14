// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

// Package protocol defines the versioned JSON message envelope that every
// message between clients and the server uses, in both directions.
package protocol

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// ProtocolVersion is the version of the message envelope this server speaks.
const ProtocolVersion = 1

// ErrorCode names a machine-readable reason in an error message's data.
type ErrorCode string

// The error codes the server sends in reply to invalid client messages.
const (
	CodeBadMessage          ErrorCode = "bad_message"
	CodeUnsupportedProtocol ErrorCode = "unsupported_protocol"
	CodeUnknownType         ErrorCode = "unknown_type"
	CodeRoomNotFound        ErrorCode = "room_not_found"
	CodeBadPassword         ErrorCode = "bad_password"
	CodeNameTaken           ErrorCode = "name_taken"
	CodeAlreadyInRoom       ErrorCode = "already_in_room"
	CodeNotHost             ErrorCode = "not_host"
	CodeTooFewPlayers       ErrorCode = "too_few_players"
	CodeGameInProgress      ErrorCode = "game_in_progress"
	CodeNotYourTurn         ErrorCode = "not_your_turn"
	CodeBadVote             ErrorCode = "bad_vote"
	CodeNoGame              ErrorCode = "no_game"
)

// Message is the envelope every message uses: a protocol version, a type
// naming the message kind, and an object payload.
type Message struct {
	V    int             `json:"v"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// DecodeError says why a client message was rejected, with the ErrorCode
// the server must send back.
type DecodeError struct {
	Code   ErrorCode
	Reason string
}

func (e *DecodeError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Reason)
}

// Encode serializes a message. A nil or empty Data is written as an empty
// object, so every encoded message carries a data object.
func Encode(m Message) ([]byte, error) {
	if len(m.Data) == 0 {
		m.Data = json.RawMessage("{}")
	}
	return json.Marshal(m)
}

// Decode parses and checks one client message against the envelope. A
// rejected message returns a *DecodeError carrying the ErrorCode to reply
// with: CodeBadMessage for input that is not valid JSON or not shaped like
// the envelope, CodeUnsupportedProtocol for a version other than
// ProtocolVersion.
func Decode(raw []byte) (Message, error) {
	var m Message
	if err := json.Unmarshal(raw, &m); err != nil {
		return Message{}, &DecodeError{Code: CodeBadMessage, Reason: "not a valid envelope"}
	}
	if m.V != ProtocolVersion {
		return Message{}, &DecodeError{
			Code:   CodeUnsupportedProtocol,
			Reason: fmt.Sprintf("protocol version %d is not supported", m.V),
		}
	}
	if m.Type == "" {
		return Message{}, &DecodeError{Code: CodeBadMessage, Reason: "missing message type"}
	}
	if len(m.Data) == 0 {
		m.Data = json.RawMessage("{}")
	} else if !bytes.HasPrefix(bytes.TrimLeft(m.Data, " \t\r\n"), []byte("{")) {
		return Message{}, &DecodeError{Code: CodeBadMessage, Reason: "data is not an object"}
	}
	return m, nil
}
