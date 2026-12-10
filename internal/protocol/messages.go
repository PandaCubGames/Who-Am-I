// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package protocol

import "encoding/json"

// The message types the server sends on its own.
const (
	TypeHello = "hello"
	TypeError = "error"
)

// HelloData is the payload of the hello message the server sends as the
// first message on every connection.
type HelloData struct {
	Protocol int    `json:"protocol"`
	Server   string `json:"server"`
}

// ErrorData is the payload of an error message replying to an invalid
// client message.
type ErrorData struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

// NewHello builds the hello message announcing the protocol version and
// the server's version string.
func NewHello(serverVersion string) Message {
	return mustMessage(TypeHello, HelloData{Protocol: ProtocolVersion, Server: serverVersion})
}

// NewError builds an error message carrying a machine-readable code and a
// human-readable explanation.
func NewError(code ErrorCode, message string) Message {
	return mustMessage(TypeError, ErrorData{Code: code, Message: message})
}

func mustMessage(typ string, data any) Message {
	raw, err := json.Marshal(data)
	if err != nil {
		// The payload types above are plain structs of strings and ints;
		// marshaling them cannot fail at runtime.
		panic(err)
	}
	return Message{V: ProtocolVersion, Type: typ, Data: raw}
}
