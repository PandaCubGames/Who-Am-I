// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package room

import (
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

// testRegistry returns a registry with a fixed random seed and a clock
// that advances one second per reading, so creation order is strict.
func testRegistry() *Registry {
	t := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	return NewRegistry(rand.New(rand.NewSource(1)), func() time.Time {
		t = t.Add(time.Second)
		return t
	})
}

func TestCreateSeatsTheCreatorAsHost(t *testing.T) {
	r := testRegistry()
	code, playerID, state, err := r.Create("Friday night", "Ana", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if len(code) != 4 || strings.ToUpper(code) != code {
		t.Errorf("code = %q, want 4 uppercase letters", code)
	}
	if strings.ContainsAny(code, "IO") {
		t.Errorf("code = %q, must not use I or O", code)
	}
	if state.Code != code || state.Name != "Friday night" {
		t.Errorf("state = %+v, want code %q and the room name", state, code)
	}
	if state.Host != playerID {
		t.Errorf("host = %q, want the creator %q", state.Host, playerID)
	}
	if len(state.Players) != 1 || state.Players[0].Name != "Ana" ||
		state.Players[0].PlayerID != playerID || !state.Players[0].Connected {
		t.Errorf("players = %+v, want one connected member named Ana", state.Players)
	}
}

func TestCodesAreUnique(t *testing.T) {
	r := testRegistry()
	seen := make(map[string]bool)
	for i := 0; i < 500; i++ {
		code, _, _, err := r.Create("Room", "Ana", "")
		if err != nil {
			t.Fatalf("Create %d: %v", i, err)
		}
		if seen[code] {
			t.Fatalf("code %q issued twice", code)
		}
		seen[code] = true
	}
}

func TestCollisionRedrawsAndExhaustionFails(t *testing.T) {
	r := testRegistry()
	r.alphabet = "AB" // 2^4 = 16 possible codes
	for i := 0; i < 16; i++ {
		// Every creation past the first collides sooner or later and
		// must redraw until it finds a free code.
		if _, _, _, err := r.Create(fmt.Sprintf("Room %d", i), "Ana", ""); err != nil {
			t.Fatalf("Create %d: %v", i, err)
		}
	}
	if len(r.rooms) != 16 {
		t.Fatalf("rooms = %d, want all 16 codes in use", len(r.rooms))
	}
	if _, _, _, err := r.Create("one too many", "Ana", ""); err == nil {
		t.Error("Create with every code taken: no error, want failure")
	}
}

func TestFind(t *testing.T) {
	r := testRegistry()
	fridayCode, _, _, err := r.Create("Friday night", "Ana", "sesame")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	officeCode, _, _, err := r.Create("Office", "Bea", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	byName := r.Find("friday")
	if len(byName) != 1 || byName[0].Code != fridayCode {
		t.Fatalf("Find(friday) = %+v, want only Friday night", byName)
	}
	if byName[0].Players != 1 || !byName[0].HasPassword {
		t.Errorf("summary = %+v, want 1 player and has_password", byName[0])
	}

	byCode := r.Find(strings.ToLower(officeCode))
	if len(byCode) != 1 || byCode[0].Code != officeCode {
		t.Fatalf("Find(%q) = %+v, want only Office", strings.ToLower(officeCode), byCode)
	}
	if byCode[0].HasPassword {
		t.Errorf("Office has_password = true, want false")
	}

	all := r.Find("")
	if len(all) != 2 {
		t.Fatalf("Find() = %+v, want both rooms", all)
	}
	if all[0].Code != officeCode || all[1].Code != fridayCode {
		t.Errorf("Find() order = %q then %q, want newest first (%q then %q)",
			all[0].Code, all[1].Code, officeCode, fridayCode)
	}

	if got := r.Find("nothing matches this"); len(got) != 0 {
		t.Errorf("Find(no match) = %+v, want none", got)
	}
}

func TestFindCapsAtFifty(t *testing.T) {
	r := testRegistry()
	for i := 0; i < 55; i++ {
		if _, _, _, err := r.Create("Room", "Ana", ""); err != nil {
			t.Fatalf("Create %d: %v", i, err)
		}
	}
	if got := r.Find(""); len(got) != 50 {
		t.Errorf("Find() lists %d rooms, want 50", len(got))
	}
}

func TestJoin(t *testing.T) {
	r := testRegistry()
	code, hostID, _, err := r.Create("Friday night", "Ana", "sesame")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	joined, playerID, state, err := r.Join(strings.ToLower(code), "Bea", "sesame")
	if err != nil {
		t.Fatalf("Join: %v", err)
	}
	if joined != code {
		t.Errorf("joined code = %q, want %q", joined, code)
	}
	if state.Host != hostID {
		t.Errorf("host = %q, want still the creator %q", state.Host, hostID)
	}
	if len(state.Players) != 2 || state.Players[0].Name != "Ana" || state.Players[1].Name != "Bea" {
		t.Fatalf("players = %+v, want Ana then Bea in seat order", state.Players)
	}
	if state.Players[1].PlayerID != playerID {
		t.Errorf("joiner id = %q, want seat 2's id %q", playerID, state.Players[1].PlayerID)
	}
}

func TestJoinErrorsChangeNothing(t *testing.T) {
	r := testRegistry()
	code, _, created, err := r.Create("Friday night", "Ana", "sesame")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	cases := []struct {
		what                       string
		code, playerName, password string
		want                       error
	}{
		{"unknown code", "ZZZZ", "Bea", "sesame", ErrRoomNotFound},
		{"wrong password", code, "Bea", "wrong", ErrBadPassword},
		{"missing password", code, "Bea", "", ErrBadPassword},
		{"taken name", code, "Ana", "sesame", ErrNameTaken},
	}
	for _, c := range cases {
		if _, _, _, err := r.Join(c.code, c.playerName, c.password); !errors.Is(err, c.want) {
			t.Errorf("Join with %s: err = %v, want %v", c.what, err, c.want)
		}
	}

	state, ok := r.State(code)
	if !ok {
		t.Fatal("room gone after failed joins")
	}
	if len(state.Players) != len(created.Players) || state.Host != created.Host {
		t.Errorf("room changed by failed joins: %+v, want %+v", state, created)
	}
}

func TestRoomsAreIndependent(t *testing.T) {
	r := testRegistry()
	codeA, _, _, err := r.Create("Room A", "Ana", "")
	if err != nil {
		t.Fatalf("Create A: %v", err)
	}
	codeB, _, _, err := r.Create("Room B", "Bea", "")
	if err != nil {
		t.Fatalf("Create B: %v", err)
	}
	if _, _, _, err := r.Join(codeB, "Ana", ""); err != nil {
		t.Fatalf("Join B with A's creator's name: %v, names are per room", err)
	}
	stateA, _ := r.State(codeA)
	stateB, _ := r.State(codeB)
	if len(stateA.Players) != 1 {
		t.Errorf("room A players = %+v, want untouched single member", stateA.Players)
	}
	if len(stateB.Players) != 2 {
		t.Errorf("room B players = %+v, want two members", stateB.Players)
	}
}
