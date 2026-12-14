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
	"github.com/coder/websocket"
)

// sendMessage writes one client message on the v1 envelope.
func sendMessage(t *testing.T, ctx context.Context, conn *websocket.Conn, typ string, data any) {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("marshal %s data: %v", typ, err)
	}
	payload, err := protocol.Encode(protocol.Message{V: protocol.ProtocolVersion, Type: typ, Data: raw})
	if err != nil {
		t.Fatalf("encode %s: %v", typ, err)
	}
	if err := conn.Write(ctx, websocket.MessageText, payload); err != nil {
		t.Fatalf("write %s: %v", typ, err)
	}
}

// wantMessage reads one message and checks its type, returning the payload.
func wantMessage(t *testing.T, ctx context.Context, conn *websocket.Conn, typ string) json.RawMessage {
	t.Helper()
	m := readMessage(t, ctx, conn)
	if m.Type != typ {
		t.Fatalf("message type = %q (data %s), want %q", m.Type, m.Data, typ)
	}
	return m.Data
}

// wantError reads one message and checks it is an error with the code.
func wantError(t *testing.T, ctx context.Context, conn *websocket.Conn, code protocol.ErrorCode) {
	t.Helper()
	raw := wantMessage(t, ctx, conn, protocol.TypeError)
	var data protocol.ErrorData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("error data: %v", err)
	}
	if data.Code != code {
		t.Fatalf("error code = %q, want %q", data.Code, code)
	}
}

// joinedData decodes a room_joined payload.
func joinedData(t *testing.T, raw json.RawMessage) protocol.RoomJoinedData {
	t.Helper()
	var data protocol.RoomJoinedData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("room_joined data: %v", err)
	}
	return data
}

// updateData decodes a room_update payload.
func updateData(t *testing.T, raw json.RawMessage) protocol.RoomUpdateData {
	t.Helper()
	var data protocol.RoomUpdateData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("room_update data: %v", err)
	}
	return data
}

// dialPastHello connects a client and consumes the hello message.
func dialPastHello(t *testing.T, ctx context.Context, ts *httptest.Server) *websocket.Conn {
	t.Helper()
	conn := dialWS(t, ctx, ts, nil)
	wantMessage(t, ctx, conn, protocol.TypeHello)
	return conn
}

func TestCreateAndJoinAcrossTwoClients(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	ana := dialPastHello(t, ctx, ts)
	defer ana.CloseNow()
	sendMessage(t, ctx, ana, protocol.TypeCreateRoom,
		map[string]string{"name": "Friday night", "player_name": "Ana"})
	created := joinedData(t, wantMessage(t, ctx, ana, protocol.TypeRoomJoined))
	if created.Host != created.PlayerID {
		t.Errorf("host = %q, want the creator %q", created.Host, created.PlayerID)
	}

	bea := dialPastHello(t, ctx, ts)
	defer bea.CloseNow()
	sendMessage(t, ctx, bea, protocol.TypeJoinRoom,
		map[string]string{"code": created.Code, "player_name": "Bea"})
	joined := joinedData(t, wantMessage(t, ctx, bea, protocol.TypeRoomJoined))

	// Ana is told, and both now see the same roster.
	update := updateData(t, wantMessage(t, ctx, ana, protocol.TypeRoomUpdate))
	if len(update.Players) != 2 || len(joined.Players) != 2 {
		t.Fatalf("rosters = %+v and %+v, want two players in both", update.Players, joined.Players)
	}
	for i := range update.Players {
		if update.Players[i] != joined.Players[i] {
			t.Errorf("seat %d differs: %+v vs %+v", i+1, update.Players[i], joined.Players[i])
		}
	}
	if update.Players[0].Name != "Ana" || update.Players[1].Name != "Bea" {
		t.Errorf("roster = %+v, want Ana then Bea in seat order", update.Players)
	}
	if update.Host != created.PlayerID {
		t.Errorf("host = %q, want still %q", update.Host, created.PlayerID)
	}
}

func TestFindRoomsAnswersOnlyTheAsker(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	ana := dialPastHello(t, ctx, ts)
	defer ana.CloseNow()
	sendMessage(t, ctx, ana, protocol.TypeCreateRoom,
		map[string]string{"name": "Friday night", "player_name": "Ana", "password": "sesame"})
	created := joinedData(t, wantMessage(t, ctx, ana, protocol.TypeRoomJoined))

	asker := dialPastHello(t, ctx, ts)
	defer asker.CloseNow()
	sendMessage(t, ctx, asker, protocol.TypeFindRooms, map[string]string{"query": "friday"})
	var listed protocol.RoomsData
	if err := json.Unmarshal(wantMessage(t, ctx, asker, protocol.TypeRooms), &listed); err != nil {
		t.Fatalf("rooms data: %v", err)
	}
	if len(listed.Rooms) != 1 || listed.Rooms[0].Code != created.Code {
		t.Fatalf("rooms = %+v, want only %q", listed.Rooms, created.Code)
	}
	if !listed.Rooms[0].HasPassword || listed.Rooms[0].Players != 1 {
		t.Errorf("summary = %+v, want has_password and 1 player", listed.Rooms[0])
	}

	// Ana got nothing from the asker's find: her next message is still
	// the answer to her own request.
	sendMessage(t, ctx, ana, protocol.TypeFindRooms, map[string]string{})
	wantMessage(t, ctx, ana, protocol.TypeRooms)
}

func TestLobbyDisconnectRemovesThePlayer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	ana := dialPastHello(t, ctx, ts)
	defer ana.CloseNow()
	sendMessage(t, ctx, ana, protocol.TypeCreateRoom,
		map[string]string{"name": "Friday night", "player_name": "Ana"})
	created := joinedData(t, wantMessage(t, ctx, ana, protocol.TypeRoomJoined))

	bea := dialPastHello(t, ctx, ts)
	sendMessage(t, ctx, bea, protocol.TypeJoinRoom,
		map[string]string{"code": created.Code, "player_name": "Bea"})
	joined := joinedData(t, wantMessage(t, ctx, bea, protocol.TypeRoomJoined))
	wantMessage(t, ctx, ana, protocol.TypeRoomUpdate)

	bea.CloseNow()

	update := updateData(t, wantMessage(t, ctx, ana, protocol.TypeRoomUpdate))
	if len(update.Players) != 1 {
		t.Fatalf("roster = %+v, want Bea removed", update.Players)
	}
	if update.Players[0].PlayerID == joined.PlayerID {
		t.Errorf("remaining seat = %+v, want Ana, not Bea", update.Players[0])
	}
	if update.Players[0].Name != "Ana" || !update.Players[0].Connected {
		t.Errorf("seat 1 = %+v, want Ana still connected", update.Players[0])
	}
	if update.Host != created.PlayerID {
		t.Errorf("host = %q, want still Ana %q", update.Host, created.PlayerID)
	}
}

func TestRoomErrorsOverTheWire(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	ana := dialPastHello(t, ctx, ts)
	defer ana.CloseNow()
	sendMessage(t, ctx, ana, protocol.TypeCreateRoom,
		map[string]string{"name": "Friday night", "player_name": "Ana"})
	created := joinedData(t, wantMessage(t, ctx, ana, protocol.TypeRoomJoined))

	// A second create from a connection already in a room.
	sendMessage(t, ctx, ana, protocol.TypeCreateRoom,
		map[string]string{"name": "Another", "player_name": "Ana"})
	wantError(t, ctx, ana, protocol.CodeAlreadyInRoom)

	other := dialPastHello(t, ctx, ts)
	defer other.CloseNow()
	sendMessage(t, ctx, other, protocol.TypeJoinRoom,
		map[string]string{"code": "ZZZZ", "player_name": "Bea"})
	wantError(t, ctx, other, protocol.CodeRoomNotFound)

	sendMessage(t, ctx, other, protocol.TypeJoinRoom,
		map[string]string{"code": created.Code, "player_name": "Ana"})
	wantError(t, ctx, other, protocol.CodeNameTaken)

	sendMessage(t, ctx, other, protocol.TypeCreateRoom,
		map[string]string{"name": "", "player_name": "Bea"})
	wantError(t, ctx, other, protocol.CodeBadMessage)
}

func TestExistingClientsAreUnaffected(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	conn := dialWS(t, ctx, ts, nil)
	defer conn.CloseNow()

	// hello first, exactly as before rooms existed.
	raw := wantMessage(t, ctx, conn, protocol.TypeHello)
	var hello protocol.HelloData
	if err := json.Unmarshal(raw, &hello); err != nil {
		t.Fatalf("hello data: %v", err)
	}
	if hello.Protocol != 1 {
		t.Errorf("hello data.protocol = %d, want 1", hello.Protocol)
	}

	// An unknown type still gets unknown_type.
	sendMessage(t, ctx, conn, "start_dancing", map[string]string{})
	wantError(t, ctx, conn, protocol.CodeUnknownType)
}
