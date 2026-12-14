// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
	"github.com/coder/websocket"
)

// decodeInto decodes a payload into out.
func decodeInto(t *testing.T, raw json.RawMessage, out any) {
	t.Helper()
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("payload does not decode: %v (%s)", err, raw)
	}
}

// table is one simulated game room: the clients in seat order, their
// player ids and the room code.
type table struct {
	conns []*websocket.Conn
	ids   []string
	code  string
}

// seatPlayers dials n clients and seats them in one room, reading every
// roster message on the way. The first is the host.
func seatPlayers(t *testing.T, ctx context.Context, ts *httptest.Server, n int) *table {
	t.Helper()
	tb := &table{}
	host := dialPastHello(t, ctx, ts)
	t.Cleanup(func() { host.CloseNow() }) //nolint:errcheck // test cleanup
	sendMessage(t, ctx, host, protocol.TypeCreateRoom,
		map[string]string{"name": "Game night", "player_name": "player 1"})
	created := joinedData(t, wantMessage(t, ctx, host, protocol.TypeRoomJoined))
	tb.conns = append(tb.conns, host)
	tb.ids = append(tb.ids, created.PlayerID)
	tb.code = created.Code

	for i := 2; i <= n; i++ {
		conn := dialPastHello(t, ctx, ts)
		t.Cleanup(func() { conn.CloseNow() }) //nolint:errcheck // test cleanup
		sendMessage(t, ctx, conn, protocol.TypeJoinRoom,
			map[string]string{"code": tb.code, "player_name": fmt.Sprintf("player %d", i)})
		joined := joinedData(t, wantMessage(t, ctx, conn, protocol.TypeRoomJoined))
		for _, earlier := range tb.conns {
			wantMessage(t, ctx, earlier, protocol.TypeRoomUpdate)
		}
		tb.conns = append(tb.conns, conn)
		tb.ids = append(tb.ids, joined.PlayerID)
	}
	return tb
}

// startGame has the host start the game and walks every client through
// identity picking, each picking "identity-of-<target>". It returns each
// client's game_started payload, indexed by seat.
func startGame(t *testing.T, ctx context.Context, tb *table) []protocol.GameStartedData {
	t.Helper()
	sendMessage(t, ctx, tb.conns[0], protocol.TypeStartGame, map[string]string{})
	for _, conn := range tb.conns {
		var pick protocol.PickForData
		decodeInto(t, wantMessage(t, ctx, conn, protocol.TypePickFor), &pick)
		sendMessage(t, ctx, conn, protocol.TypePickIdentity,
			map[string]string{"identity": "identity-of-" + pick.PlayerID})
	}
	started := make([]protocol.GameStartedData, len(tb.conns))
	for i, conn := range tb.conns {
		decodeInto(t, wantMessage(t, ctx, conn, protocol.TypeGameStarted), &started[i])
	}
	return started
}

func TestGameMessagesOutsideAGame(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	conn := dialPastHello(t, ctx, ts)
	defer conn.CloseNow() //nolint:errcheck // test cleanup

	// Outside any room, every game message gets no_game and the
	// connection stays open.
	sendMessage(t, ctx, conn, protocol.TypeAsk, map[string]string{"text": "Am I alive?"})
	wantError(t, ctx, conn, protocol.CodeNoGame)
	sendMessage(t, ctx, conn, protocol.TypeStartGame, map[string]string{})
	wantError(t, ctx, conn, protocol.CodeNoGame)
	sendMessage(t, ctx, conn, protocol.TypeVote,
		map[string]string{"question_id": "q1", "vote": "yes"})
	wantError(t, ctx, conn, protocol.CodeNoGame)

	// An unknown type is still answered exactly as before.
	sendMessage(t, ctx, conn, "game_state", map[string]string{})
	wantError(t, ctx, conn, protocol.CodeUnknownType)

	// In a room without a game, a game message still gets no_game.
	sendMessage(t, ctx, conn, protocol.TypeCreateRoom,
		map[string]string{"name": "Quiet room", "player_name": "Ana"})
	wantMessage(t, ctx, conn, protocol.TypeRoomJoined)
	sendMessage(t, ctx, conn, protocol.TypeGuess, map[string]string{"name": "Ada"})
	wantError(t, ctx, conn, protocol.CodeNoGame)
}

func TestStartGameGates(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	tb := seatPlayers(t, ctx, ts, 2)
	// Not the host.
	sendMessage(t, ctx, tb.conns[1], protocol.TypeStartGame, map[string]string{})
	wantError(t, ctx, tb.conns[1], protocol.CodeNotHost)

	startGame(t, ctx, tb)
	// A second start while the game runs.
	sendMessage(t, ctx, tb.conns[0], protocol.TypeStartGame, map[string]string{})
	wantError(t, ctx, tb.conns[0], protocol.CodeGameInProgress)
}

func TestJoiningMidGameWaitsForTheNextGame(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	tb := seatPlayers(t, ctx, ts, 2)
	startGame(t, ctx, tb)

	late := dialPastHello(t, ctx, ts)
	defer late.CloseNow() //nolint:errcheck // test cleanup
	sendMessage(t, ctx, late, protocol.TypeJoinRoom,
		map[string]string{"code": tb.code, "player_name": "latecomer"})
	wantMessage(t, ctx, late, protocol.TypeRoomJoined)

	// The joiner is not in the running game.
	sendMessage(t, ctx, late, protocol.TypeVote,
		map[string]string{"question_id": "q1", "vote": "yes"})
	wantError(t, ctx, late, protocol.CodeNoGame)
	sendMessage(t, ctx, late, protocol.TypeAsk, map[string]string{"text": "Can I play?"})
	wantError(t, ctx, late, protocol.CodeNoGame)
}

func TestDisconnectMidGameIsSkipped(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	tb := seatPlayers(t, ctx, ts, 3)
	startGame(t, ctx, tb)

	// The third player drops; the two others see it and keep playing.
	tb.conns[2].CloseNow() //nolint:errcheck // the disconnect under test
	for _, conn := range tb.conns[:2] {
		update := updateData(t, wantMessage(t, ctx, conn, protocol.TypeRoomUpdate))
		if len(update.Players) != 3 || update.Players[2].Connected {
			t.Fatalf("roster = %+v, want the third player kept and marked disconnected", update.Players)
		}
	}

	// No game_ended: the first player asks and the vote resolves with the
	// one remaining voter.
	sendMessage(t, ctx, tb.conns[0], protocol.TypeAsk, map[string]string{"text": "Am I alive?"})
	for _, conn := range tb.conns[:2] {
		wantMessage(t, ctx, conn, protocol.TypeQuestionAsked)
	}
	sendMessage(t, ctx, tb.conns[1], protocol.TypeVote,
		map[string]string{"question_id": "q1", "vote": "yes"})
	for _, conn := range tb.conns[:2] {
		var votes protocol.VotesData
		decodeInto(t, wantMessage(t, ctx, conn, protocol.TypeVotes), &votes)
		if votes.Tally != (protocol.QuestionTally{Yes: 1}) {
			t.Fatalf("tally = %+v, want only the one vote cast", votes.Tally)
		}
		var turn protocol.TurnData
		decodeInto(t, wantMessage(t, ctx, conn, protocol.TypeTurn), &turn)
		if turn.PlayerID != tb.ids[1] {
			t.Fatalf("turn = %s, want %s", turn.PlayerID, tb.ids[1])
		}
	}
}

func TestDisconnectBelowTwoPlayersEndsTheGame(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	tb := seatPlayers(t, ctx, ts, 2)
	startGame(t, ctx, tb)

	tb.conns[1].CloseNow() //nolint:errcheck // the disconnect under test
	survivor := tb.conns[0]

	// The survivor sees the disconnect, the end of the game, and the
	// dropped seat cleared once the game is over.
	update := updateData(t, wantMessage(t, ctx, survivor, protocol.TypeRoomUpdate))
	if len(update.Players) != 2 || update.Players[1].Connected {
		t.Fatalf("roster = %+v, want the second player marked disconnected", update.Players)
	}
	var endedMsg protocol.GameEndedData
	decodeInto(t, wantMessage(t, ctx, survivor, protocol.TypeGameEnded), &endedMsg)
	if endedMsg.Reason != protocol.EndPlayerLeft || endedMsg.PlayerID != tb.ids[1] {
		t.Fatalf("game_ended = %+v, want player_left naming %s", endedMsg, tb.ids[1])
	}
	update = updateData(t, wantMessage(t, ctx, survivor, protocol.TypeRoomUpdate))
	if len(update.Players) != 1 {
		t.Fatalf("roster after the game = %+v, want the dropped seat cleared", update.Players)
	}

	// The host can start a new game once someone joins again.
	sendMessage(t, ctx, survivor, protocol.TypeAsk, map[string]string{"text": "Anyone?"})
	wantError(t, ctx, survivor, protocol.CodeNoGame)
}
