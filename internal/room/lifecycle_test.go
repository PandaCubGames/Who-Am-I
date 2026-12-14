// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package room

import (
	"errors"
	"math/rand"
	"testing"
	"time"
)

// clockRegistry returns a registry whose time only moves when the test
// moves it.
func clockRegistry() (*Registry, *time.Time) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	return NewRegistry(rand.New(rand.NewSource(1)), func() time.Time { return now }), &now
}

// threeSeats creates a room with Ana as host and seats Bea and Cid.
func threeSeats(t *testing.T, r *Registry) (code string, ids [3]string) {
	t.Helper()
	code, hostID, _, err := r.Create("Friday night", "Ana", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	ids[0] = hostID
	for i, name := range []string{"Bea", "Cid"} {
		_, id, _, err := r.Join(code, name, "")
		if err != nil {
			t.Fatalf("Join %s: %v", name, err)
		}
		ids[i+1] = id
	}
	return code, ids
}

func TestLeaveRemovesTheSeat(t *testing.T) {
	r, _ := clockRegistry()
	code, ids := threeSeats(t, r)

	state, ok := r.Leave(code, ids[1])
	if !ok {
		t.Fatal("Leave: room gone")
	}
	if len(state.Players) != 2 {
		t.Fatalf("players = %+v, want Bea's seat removed", state.Players)
	}
	if state.Players[0].PlayerID != ids[0] || state.Players[1].PlayerID != ids[2] {
		t.Errorf("players = %+v, want Ana then Cid in their original order", state.Players)
	}
	if state.Host != ids[0] {
		t.Errorf("host = %q, want unchanged %q", state.Host, ids[0])
	}
	for _, p := range state.Players {
		if !p.Connected {
			t.Errorf("player %+v marked disconnected, want everyone in a lobby connected", p)
		}
	}
}

func TestTheNameIsFreeAgain(t *testing.T) {
	r, _ := clockRegistry()
	code, ids := threeSeats(t, r)
	r.Leave(code, ids[1])

	_, _, state, err := r.Join(code, "Bea", "")
	if err != nil {
		t.Fatalf("Join with a left member's name: %v, want the name free again", err)
	}
	if len(state.Players) != 3 || state.Players[2].Name != "Bea" {
		t.Errorf("players = %+v, want the new Bea seated last", state.Players)
	}
}

func TestHostHandoverToTheSecondSeat(t *testing.T) {
	r, _ := clockRegistry()
	code, ids := threeSeats(t, r)

	state, _ := r.Leave(code, ids[0])
	if state.Host != ids[1] {
		t.Errorf("host = %q, want the second seat %q", state.Host, ids[1])
	}

	// The new host leaves too: the third seat takes over.
	state, _ = r.Leave(code, ids[1])
	if state.Host != ids[2] {
		t.Errorf("host = %q, want the third seat %q", state.Host, ids[2])
	}
}

func TestJoiningARoomEveryoneLeftMakesTheJoinerHost(t *testing.T) {
	r, _ := clockRegistry()
	code, ids := threeSeats(t, r)
	for _, id := range ids {
		r.Leave(code, id)
	}

	_, playerID, state, err := r.Join(code, "Dan", "")
	if err != nil {
		t.Fatalf("Join a memberless room: %v", err)
	}
	if state.Host != playerID {
		t.Errorf("host = %q, want the reviving joiner %q", state.Host, playerID)
	}
	if len(state.Players) != 1 {
		t.Errorf("players = %+v, want only Dan", state.Players)
	}
}

func TestEmptyRoomExpiresAfterTwoHours(t *testing.T) {
	r, now := clockRegistry()
	code, playerID, _, err := r.Create("Friday night", "Ana", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	r.Leave(code, playerID)

	// One moment before two hours: still listed and still joinable.
	*now = now.Add(2*time.Hour - time.Nanosecond)
	if got := r.Find(""); len(got) != 1 {
		t.Fatalf("Find just before expiry = %+v, want the room", got)
	}

	// Exactly two hours empty: gone.
	*now = now.Add(time.Nanosecond)
	if got := r.Find(""); len(got) != 0 {
		t.Errorf("Find at expiry = %+v, want none", got)
	}
	if _, _, _, err := r.Join(code, "Bea", ""); !errors.Is(err, ErrRoomNotFound) {
		t.Errorf("Join an expired room: err = %v, want %v", err, ErrRoomNotFound)
	}
}

func TestJoinJustBeforeExpiryKeepsTheRoom(t *testing.T) {
	r, now := clockRegistry()
	code, playerID, _, err := r.Create("Friday night", "Ana", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	r.Leave(code, playerID)

	*now = now.Add(2*time.Hour - time.Minute)
	if _, _, _, err := r.Join(code, "Bea", ""); err != nil {
		t.Fatalf("Join just before expiry: %v", err)
	}

	// The join cleared the emptiness: two more hours later the room is
	// still there, because Bea is a member.
	*now = now.Add(2 * time.Hour)
	if got := r.Find(""); len(got) != 1 {
		t.Errorf("Find after a rescuing join = %+v, want the room kept", got)
	}
}

func TestSweepRemovesExpiredRooms(t *testing.T) {
	r, now := clockRegistry()
	code, playerID, _, err := r.Create("Friday night", "Ana", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	r.Leave(code, playerID)

	*now = now.Add(2 * time.Hour)
	r.Sweep()
	if _, ok := r.State(code); ok {
		t.Error("room still there after Sweep past its expiry")
	}
}
