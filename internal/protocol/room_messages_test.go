// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package protocol

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestNewRooms(t *testing.T) {
	envelope, data := decodeFields(t, NewRooms([]RoomSummary{
		{Code: "ABCD", Name: "Friday night", Players: 3, HasPassword: true},
	}))
	if string(envelope["v"]) != "1" {
		t.Errorf(`v = %s, want 1`, envelope["v"])
	}
	if string(envelope["type"]) != `"rooms"` {
		t.Errorf(`type = %s, want "rooms"`, envelope["type"])
	}
	var rooms []map[string]json.RawMessage
	if err := json.Unmarshal(data["rooms"], &rooms); err != nil {
		t.Fatalf("data.rooms is not an array of objects: %v", err)
	}
	if len(rooms) != 1 {
		t.Fatalf("len(rooms) = %d, want 1", len(rooms))
	}
	r := rooms[0]
	if string(r["code"]) != `"ABCD"` {
		t.Errorf(`code = %s, want "ABCD"`, r["code"])
	}
	if string(r["name"]) != `"Friday night"` {
		t.Errorf(`name = %s, want "Friday night"`, r["name"])
	}
	if string(r["players"]) != "3" {
		t.Errorf(`players = %s, want 3`, r["players"])
	}
	if string(r["has_password"]) != "true" {
		t.Errorf(`has_password = %s, want true`, r["has_password"])
	}
}

func TestNewRoomsNilListsEmptyArray(t *testing.T) {
	_, data := decodeFields(t, NewRooms(nil))
	if string(data["rooms"]) != "[]" {
		t.Errorf(`data.rooms = %s, want []`, data["rooms"])
	}
}

func TestNewRoomJoined(t *testing.T) {
	envelope, data := decodeFields(t, NewRoomJoined(RoomJoinedData{
		PlayerID: "p2",
		RoomUpdateData: RoomUpdateData{
			Code: "ABCD",
			Name: "Friday night",
			Host: "p1",
			Players: []RoomPlayer{
				{PlayerID: "p1", Name: "Ana", Connected: true},
				{PlayerID: "p2", Name: "Bea", Connected: true},
			},
		},
	}))
	if string(envelope["v"]) != "1" {
		t.Errorf(`v = %s, want 1`, envelope["v"])
	}
	if string(envelope["type"]) != `"room_joined"` {
		t.Errorf(`type = %s, want "room_joined"`, envelope["type"])
	}
	if string(data["player_id"]) != `"p2"` {
		t.Errorf(`player_id = %s, want "p2"`, data["player_id"])
	}
	if string(data["code"]) != `"ABCD"` {
		t.Errorf(`code = %s, want "ABCD"`, data["code"])
	}
	if string(data["name"]) != `"Friday night"` {
		t.Errorf(`name = %s, want "Friday night"`, data["name"])
	}
	if string(data["host"]) != `"p1"` {
		t.Errorf(`host = %s, want "p1"`, data["host"])
	}
	var players []map[string]json.RawMessage
	if err := json.Unmarshal(data["players"], &players); err != nil {
		t.Fatalf("data.players is not an array of objects: %v", err)
	}
	if len(players) != 2 {
		t.Fatalf("len(players) = %d, want 2", len(players))
	}
	if string(players[0]["player_id"]) != `"p1"` || string(players[0]["name"]) != `"Ana"` ||
		string(players[0]["connected"]) != "true" {
		t.Errorf("players[0] = %v, want p1/Ana/connected", players[0])
	}
}

func TestNewRoomUpdate(t *testing.T) {
	envelope, data := decodeFields(t, NewRoomUpdate(RoomUpdateData{
		Code: "ABCD",
		Name: "Friday night",
		Host: "p1",
		Players: []RoomPlayer{
			{PlayerID: "p1", Name: "Ana", Connected: true},
			{PlayerID: "p2", Name: "Bea", Connected: false},
		},
	}))
	if string(envelope["type"]) != `"room_update"` {
		t.Errorf(`type = %s, want "room_update"`, envelope["type"])
	}
	if string(envelope["v"]) != "1" {
		t.Errorf(`v = %s, want 1`, envelope["v"])
	}
	if string(data["host"]) != `"p1"` {
		t.Errorf(`host = %s, want "p1"`, data["host"])
	}
	var players []map[string]json.RawMessage
	if err := json.Unmarshal(data["players"], &players); err != nil {
		t.Fatalf("data.players is not an array of objects: %v", err)
	}
	if string(players[1]["connected"]) != "false" {
		t.Errorf(`players[1].connected = %s, want false`, players[1]["connected"])
	}
}

func TestNoServerRoomMessageCarriesAPassword(t *testing.T) {
	messages := []Message{
		NewRooms([]RoomSummary{{Code: "ABCD", Name: "Friday night", Players: 1, HasPassword: true}}),
		NewRoomJoined(RoomJoinedData{PlayerID: "p1", RoomUpdateData: RoomUpdateData{
			Code: "ABCD", Name: "Friday night", Host: "p1",
			Players: []RoomPlayer{{PlayerID: "p1", Name: "Ana", Connected: true}},
		}}),
		NewRoomUpdate(RoomUpdateData{Code: "ABCD", Name: "Friday night", Host: "p1",
			Players: []RoomPlayer{{PlayerID: "p1", Name: "Ana", Connected: true}}}),
	}
	for _, m := range messages {
		raw, err := Encode(m)
		if err != nil {
			t.Fatalf("Encode(%s): %v", m.Type, err)
		}
		if strings.Contains(string(raw), `"password"`) {
			t.Errorf("%s carries a password field: %s", m.Type, raw)
		}
	}
}

func wantBadMessage(t *testing.T, err error, what string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: no error, want bad_message", what)
	}
	var de *DecodeError
	if !errors.As(err, &de) {
		t.Fatalf("%s: error is %v, want *DecodeError", what, err)
	}
	if de.Code != CodeBadMessage {
		t.Errorf("%s: code = %s, want bad_message", what, de.Code)
	}
}

func TestDecodeCreateRoom(t *testing.T) {
	got, err := DecodeCreateRoom(json.RawMessage(
		`{"name": "  Friday night ", "player_name": "Ana", "password": "sesame"}`))
	if err != nil {
		t.Fatalf("DecodeCreateRoom: %v", err)
	}
	want := CreateRoomData{Name: "Friday night", PlayerName: "Ana", Password: "sesame"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}

	got, err = DecodeCreateRoom(json.RawMessage(`{"name": "Office", "player_name": "Bea"}`))
	if err != nil {
		t.Fatalf("DecodeCreateRoom without password: %v", err)
	}
	if got.Password != "" {
		t.Errorf("password = %q, want empty", got.Password)
	}
}

func TestDecodeCreateRoomRejectsBadFields(t *testing.T) {
	long := strings.Repeat("ä", 51) // 51 code points, more bytes
	cases := []struct {
		what string
		raw  string
	}{
		{"missing name", `{"player_name": "Ana"}`},
		{"empty name", `{"name": "   ", "player_name": "Ana"}`},
		{"overlong name", `{"name": "` + long + `", "player_name": "Ana"}`},
		{"missing player name", `{"name": "Friday night"}`},
		{"empty player name", `{"name": "Friday night", "player_name": ""}`},
		{"overlong player name", `{"name": "Friday night", "player_name": "` + strings.Repeat("é", 31) + `"}`},
		{"empty password", `{"name": "Friday night", "player_name": "Ana", "password": "  "}`},
		{"overlong password", `{"name": "Friday night", "player_name": "Ana", "password": "` + strings.Repeat("ü", 101) + `"}`},
		{"not an object shape", `{"name": {"nested": true}, "player_name": "Ana"}`},
	}
	for _, c := range cases {
		_, err := DecodeCreateRoom(json.RawMessage(c.raw))
		wantBadMessage(t, err, "create_room with "+c.what)
	}
}

func TestDecodeCreateRoomAcceptsLimitLengths(t *testing.T) {
	raw := `{"name": "` + strings.Repeat("ä", 50) + `", "player_name": "` +
		strings.Repeat("é", 30) + `", "password": "` + strings.Repeat("ü", 100) + `"}`
	if _, err := DecodeCreateRoom(json.RawMessage(raw)); err != nil {
		t.Errorf("fields at their limits rejected: %v", err)
	}
}

func TestDecodeJoinRoom(t *testing.T) {
	got, err := DecodeJoinRoom(json.RawMessage(
		`{"code": " abcd ", "player_name": " Bea ", "password": "sesame"}`))
	if err != nil {
		t.Fatalf("DecodeJoinRoom: %v", err)
	}
	want := JoinRoomData{Code: "abcd", PlayerName: "Bea", Password: "sesame"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestDecodeJoinRoomRejectsBadFields(t *testing.T) {
	cases := []struct {
		what string
		raw  string
	}{
		{"missing code", `{"player_name": "Bea"}`},
		{"empty code", `{"code": " ", "player_name": "Bea"}`},
		{"missing player name", `{"code": "ABCD"}`},
		{"overlong player name", `{"code": "ABCD", "player_name": "` + strings.Repeat("x", 31) + `"}`},
		{"empty password", `{"code": "ABCD", "player_name": "Bea", "password": ""}`},
		{"overlong password", `{"code": "ABCD", "player_name": "Bea", "password": "` + strings.Repeat("x", 101) + `"}`},
	}
	for _, c := range cases {
		_, err := DecodeJoinRoom(json.RawMessage(c.raw))
		wantBadMessage(t, err, "join_room with "+c.what)
	}
}

func TestDecodeFindRooms(t *testing.T) {
	got, err := DecodeFindRooms(json.RawMessage(`{"query": " friday "}`))
	if err != nil {
		t.Fatalf("DecodeFindRooms: %v", err)
	}
	if got.Query != "friday" {
		t.Errorf("query = %q, want %q", got.Query, "friday")
	}

	got, err = DecodeFindRooms(json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("DecodeFindRooms without query: %v", err)
	}
	if got.Query != "" {
		t.Errorf("query = %q, want empty", got.Query)
	}

	_, err = DecodeFindRooms(json.RawMessage(`{"query": 7}`))
	wantBadMessage(t, err, "find_rooms with a non-string query")
}
