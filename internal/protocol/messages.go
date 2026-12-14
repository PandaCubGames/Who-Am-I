// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package protocol

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// The message types the server sends on its own.
const (
	TypeHello = "hello"
	TypeError = "error"
)

// The room message types: three the client sends, three the server answers
// or broadcasts with.
const (
	TypeCreateRoom = "create_room"
	TypeJoinRoom   = "join_room"
	TypeFindRooms  = "find_rooms"
	TypeRoomJoined = "room_joined"
	TypeRoomUpdate = "room_update"
	TypeRooms      = "rooms"
)

// Field limits for create_room and join_room, in Unicode code points after
// trimming spaces.
const (
	MaxRoomNameLen   = 50
	MaxPlayerNameLen = 30
	MaxPasswordLen   = 100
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

// CreateRoomData is the payload of a client's create_room message, already
// trimmed and checked by DecodeCreateRoom.
type CreateRoomData struct {
	Name       string
	PlayerName string
	Password   string // empty when the room has no password
}

// JoinRoomData is the payload of a client's join_room message, already
// trimmed and checked by DecodeJoinRoom.
type JoinRoomData struct {
	Code       string
	PlayerName string
	Password   string // empty when no password was given
}

// FindRoomsData is the payload of a client's find_rooms message.
type FindRoomsData struct {
	Query string
}

// RoomSummary is one room in a rooms list. Players counts the room's
// members, connected or not. The password itself never travels.
type RoomSummary struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Players     int    `json:"players"`
	HasPassword bool   `json:"has_password"`
}

// RoomsData is the payload of a rooms message answering find_rooms.
type RoomsData struct {
	Rooms []RoomSummary `json:"rooms"`
}

// RoomPlayer is one member in a room's roster, in seat order.
type RoomPlayer struct {
	PlayerID  string `json:"player_id"`
	Name      string `json:"name"`
	Connected bool   `json:"connected"`
}

// RoomUpdateData is the payload of a room_update broadcast: the whole lobby
// as it stands. Host is a member's player id.
type RoomUpdateData struct {
	Code    string       `json:"code"`
	Name    string       `json:"name"`
	Host    string       `json:"host"`
	Players []RoomPlayer `json:"players"`
}

// RoomJoinedData is the payload of a room_joined answer: the same room
// state as room_update plus the joiner's own player id.
type RoomJoinedData struct {
	PlayerID string `json:"player_id"`
	RoomUpdateData
}

// NewRooms builds a rooms message listing the given rooms. A nil list is
// sent as an empty array, so the payload always carries a rooms array.
func NewRooms(rooms []RoomSummary) Message {
	if rooms == nil {
		rooms = []RoomSummary{}
	}
	return mustMessage(TypeRooms, RoomsData{Rooms: rooms})
}

// NewRoomJoined builds the room_joined answer for the member who just
// created or joined the room.
func NewRoomJoined(data RoomJoinedData) Message {
	return mustMessage(TypeRoomJoined, data)
}

// NewRoomUpdate builds the room_update broadcast carrying the whole lobby.
func NewRoomUpdate(data RoomUpdateData) Message {
	return mustMessage(TypeRoomUpdate, data)
}

// wireCreateRoom mirrors the create_room wire payload. Password is a
// pointer so a password that was given but empty is told apart from no
// password at all.
type wireCreateRoom struct {
	Name       string  `json:"name"`
	PlayerName string  `json:"player_name"`
	Password   *string `json:"password"`
}

type wireJoinRoom struct {
	Code       string  `json:"code"`
	PlayerName string  `json:"player_name"`
	Password   *string `json:"password"`
}

type wireFindRooms struct {
	Query string `json:"query"`
}

// DecodeCreateRoom parses and checks a create_room payload. A missing,
// empty or overlong field returns a *DecodeError with CodeBadMessage.
func DecodeCreateRoom(data json.RawMessage) (CreateRoomData, error) {
	var w wireCreateRoom
	if err := json.Unmarshal(data, &w); err != nil {
		return CreateRoomData{}, &DecodeError{Code: CodeBadMessage, Reason: "create_room: data is not shaped right"}
	}
	name, err := checkField("name", w.Name, MaxRoomNameLen)
	if err != nil {
		return CreateRoomData{}, err
	}
	playerName, err := checkField("player_name", w.PlayerName, MaxPlayerNameLen)
	if err != nil {
		return CreateRoomData{}, err
	}
	password, err := checkPassword(w.Password)
	if err != nil {
		return CreateRoomData{}, err
	}
	return CreateRoomData{Name: name, PlayerName: playerName, Password: password}, nil
}

// DecodeJoinRoom parses and checks a join_room payload. A missing, empty
// or overlong field returns a *DecodeError with CodeBadMessage.
func DecodeJoinRoom(data json.RawMessage) (JoinRoomData, error) {
	var w wireJoinRoom
	if err := json.Unmarshal(data, &w); err != nil {
		return JoinRoomData{}, &DecodeError{Code: CodeBadMessage, Reason: "join_room: data is not shaped right"}
	}
	code := strings.TrimSpace(w.Code)
	if code == "" {
		return JoinRoomData{}, &DecodeError{Code: CodeBadMessage, Reason: "code is missing or empty"}
	}
	playerName, err := checkField("player_name", w.PlayerName, MaxPlayerNameLen)
	if err != nil {
		return JoinRoomData{}, err
	}
	password, err := checkPassword(w.Password)
	if err != nil {
		return JoinRoomData{}, err
	}
	return JoinRoomData{Code: code, PlayerName: playerName, Password: password}, nil
}

// DecodeFindRooms parses a find_rooms payload. The query is optional; a
// malformed payload returns a *DecodeError with CodeBadMessage.
func DecodeFindRooms(data json.RawMessage) (FindRoomsData, error) {
	var w wireFindRooms
	if err := json.Unmarshal(data, &w); err != nil {
		return FindRoomsData{}, &DecodeError{Code: CodeBadMessage, Reason: "find_rooms: data is not shaped right"}
	}
	return FindRoomsData{Query: strings.TrimSpace(w.Query)}, nil
}

// checkField trims a required field and checks its length in code points.
func checkField(field, value string, maxLen int) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", &DecodeError{Code: CodeBadMessage, Reason: field + " is missing or empty"}
	}
	if utf8.RuneCountInString(value) > maxLen {
		return "", &DecodeError{Code: CodeBadMessage, Reason: field + " is too long"}
	}
	return value, nil
}

// checkPassword trims an optional password. Absent means no password; a
// password that was given must be 1–MaxPasswordLen code points.
func checkPassword(p *string) (string, error) {
	if p == nil {
		return "", nil
	}
	value := strings.TrimSpace(*p)
	if value == "" {
		return "", &DecodeError{Code: CodeBadMessage, Reason: "password is empty"}
	}
	if utf8.RuneCountInString(value) > MaxPasswordLen {
		return "", &DecodeError{Code: CodeBadMessage, Reason: "password is too long"}
	}
	return value, nil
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
