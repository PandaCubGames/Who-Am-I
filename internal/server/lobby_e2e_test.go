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

// TestLobbyEndToEnd walks the acceptance path of issue #5 over httptest:
// create a password-protected room, find it by name and by code, fail a
// wrong password, join with the right one, watch the roster in seat order
// with the host marked, and bounce a taken name without touching the room.
func TestLobbyEndToEnd(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	// Ana creates a password-protected room.
	ana := dialPastHello(t, ctx, ts)
	defer ana.CloseNow()
	sendMessage(t, ctx, ana, protocol.TypeCreateRoom,
		map[string]string{"name": "Friday night", "player_name": "Ana", "password": "sesame"})
	created := joinedData(t, wantMessage(t, ctx, ana, protocol.TypeRoomJoined))
	if created.Host != created.PlayerID {
		t.Fatalf("host = %q, want the creator %q", created.Host, created.PlayerID)
	}

	// Bea finds it by name, then by code.
	bea := dialPastHello(t, ctx, ts)
	defer bea.CloseNow()
	for _, query := range []string{"friday", created.Code} {
		sendMessage(t, ctx, bea, protocol.TypeFindRooms, map[string]string{"query": query})
		var listed protocol.RoomsData
		if err := json.Unmarshal(wantMessage(t, ctx, bea, protocol.TypeRooms), &listed); err != nil {
			t.Fatalf("rooms data: %v", err)
		}
		if len(listed.Rooms) != 1 || listed.Rooms[0].Code != created.Code {
			t.Fatalf("find %q = %+v, want only the room %q", query, listed.Rooms, created.Code)
		}
		if !listed.Rooms[0].HasPassword {
			t.Errorf("find %q: has_password = false, want true", query)
		}
	}

	// A wrong password is refused.
	sendMessage(t, ctx, bea, protocol.TypeJoinRoom,
		map[string]string{"code": created.Code, "player_name": "Bea", "password": "open sesame"})
	wantError(t, ctx, bea, protocol.CodeBadPassword)

	// The right password seats Bea; both see the same two-seat roster.
	sendMessage(t, ctx, bea, protocol.TypeJoinRoom,
		map[string]string{"code": created.Code, "player_name": "Bea", "password": "sesame"})
	joined := joinedData(t, wantMessage(t, ctx, bea, protocol.TypeRoomJoined))
	update := updateData(t, wantMessage(t, ctx, ana, protocol.TypeRoomUpdate))
	for who, roster := range map[string]protocol.RoomUpdateData{"Bea": joined.RoomUpdateData, "Ana": update} {
		if len(roster.Players) != 2 ||
			roster.Players[0].Name != "Ana" || roster.Players[1].Name != "Bea" {
			t.Fatalf("%s's roster = %+v, want Ana then Bea in seat order", who, roster.Players)
		}
		if roster.Host != created.PlayerID {
			t.Errorf("%s's host = %q, want Ana %q marked as host", who, roster.Host, created.PlayerID)
		}
	}

	// A third client with a taken name is bounced and the roster stands.
	cid := dialPastHello(t, ctx, ts)
	defer cid.CloseNow()
	sendMessage(t, ctx, cid, protocol.TypeJoinRoom,
		map[string]string{"code": created.Code, "player_name": "Bea", "password": "sesame"})
	wantError(t, ctx, cid, protocol.CodeNameTaken)

	// The roster is intact: Cid can still join under a free name, and the
	// roster everyone then sees is Ana, Bea, Cid — nothing was lost.
	sendMessage(t, ctx, cid, protocol.TypeJoinRoom,
		map[string]string{"code": created.Code, "player_name": "Cid", "password": "sesame"})
	final := joinedData(t, wantMessage(t, ctx, cid, protocol.TypeRoomJoined))
	if len(final.Players) != 3 ||
		final.Players[0].Name != "Ana" || final.Players[1].Name != "Bea" || final.Players[2].Name != "Cid" {
		t.Fatalf("final roster = %+v, want Ana, Bea, Cid in seat order", final.Players)
	}
	if final.Host != created.PlayerID {
		t.Errorf("final host = %q, want still Ana", final.Host)
	}
	// Both earlier members are told.
	uAna := updateData(t, wantMessage(t, ctx, ana, protocol.TypeRoomUpdate))
	uBea := updateData(t, wantMessage(t, ctx, bea, protocol.TypeRoomUpdate))
	if len(uAna.Players) != 3 || len(uBea.Players) != 3 {
		t.Errorf("updates = %+v and %+v, want three seats in both", uAna.Players, uBea.Players)
	}
}
