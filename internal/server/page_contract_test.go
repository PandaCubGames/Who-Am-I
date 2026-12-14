// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
)

// keysOf unmarshals a JSON object and reports whether every wanted key is
// present, naming the missing ones.
func wantKeys(t *testing.T, what string, raw json.RawMessage, keys ...string) map[string]json.RawMessage {
	t.Helper()
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("%s is not a JSON object: %v", what, err)
	}
	for _, k := range keys {
		if _, ok := obj[k]; !ok {
			t.Errorf("%s misses the %q key the page reads", what, k)
		}
	}
	return obj
}

// TestLobbyMessagesCarryWhatThePageReads walks the lobby wire exchanges
// the page depends on and asserts the raw JSON keys it dereferences:
// room_joined (player_id, code, name, host, players[].player_id/name/
// connected) and the rooms list (code, name, players, has_password).
func TestLobbyMessagesCarryWhatThePageReads(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	creator := dialPastHello(t, ctx, ts)
	defer creator.CloseNow() //nolint:errcheck // test cleanup
	sendMessage(t, ctx, creator, protocol.TypeCreateRoom, map[string]any{
		"name": "Page contract", "player_name": "Ana", "password": "sesame",
	})
	joined := wantKeys(t, "room_joined",
		wantMessage(t, ctx, creator, protocol.TypeRoomJoined),
		"player_id", "code", "name", "host", "players")

	var players []map[string]json.RawMessage
	if err := json.Unmarshal(joined["players"], &players); err != nil {
		t.Fatalf("room_joined players is not an array of objects: %v", err)
	}
	if len(players) != 1 {
		t.Fatalf("room_joined players has %d entries, want 1", len(players))
	}
	for _, k := range []string{"player_id", "name", "connected"} {
		if _, ok := players[0][k]; !ok {
			t.Errorf("room_joined players[0] misses the %q key the page reads", k)
		}
	}

	finder := dialPastHello(t, ctx, ts)
	defer finder.CloseNow() //nolint:errcheck // test cleanup
	sendMessage(t, ctx, finder, protocol.TypeFindRooms, map[string]any{"query": "page"})
	roomsRaw := wantKeys(t, "rooms", wantMessage(t, ctx, finder, protocol.TypeRooms), "rooms")
	var rooms []json.RawMessage
	if err := json.Unmarshal(roomsRaw["rooms"], &rooms); err != nil {
		t.Fatalf("rooms.rooms is not an array: %v", err)
	}
	if len(rooms) != 1 {
		t.Fatalf("rooms lists %d rooms, want 1", len(rooms))
	}
	entry := wantKeys(t, "rooms[0]", rooms[0], "code", "name", "players", "has_password")
	var hasPassword bool
	if err := json.Unmarshal(entry["has_password"], &hasPassword); err != nil || !hasPassword {
		t.Errorf("rooms[0].has_password = %s, want true", entry["has_password"])
	}

	var code string
	if err := json.Unmarshal(joined["code"], &code); err != nil {
		t.Fatalf("room_joined code: %v", err)
	}
	sendMessage(t, ctx, finder, protocol.TypeJoinRoom, map[string]any{
		"code": code, "player_name": "Bo", "password": "sesame",
	})
	wantMessage(t, ctx, finder, protocol.TypeRoomJoined)

	// The creator's broadcast carries the same roster shape the page reads.
	update := wantKeys(t, "room_update",
		wantMessage(t, ctx, creator, protocol.TypeRoomUpdate),
		"code", "name", "host", "players")
	if err := json.Unmarshal(update["players"], &players); err != nil {
		t.Fatalf("room_update players: %v", err)
	}
	if len(players) != 2 {
		t.Fatalf("room_update players has %d entries, want 2", len(players))
	}
}
