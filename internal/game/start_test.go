// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package game

import (
	"errors"
	"math/rand"
	"testing"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
)

// fourMembers is a connected four-member room, host first.
func fourMembers() []Member {
	return []Member{
		{ID: "p1", Name: "Ana", Connected: true},
		{ID: "p2", Name: "Bo", Connected: true},
		{ID: "p3", Name: "Cem", Connected: true},
		{ID: "p4", Name: "Dia", Connected: true},
	}
}

func seeded(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed)) }

func wantRuleError(t *testing.T, err error, code protocol.ErrorCode, what string) {
	t.Helper()
	var re *RuleError
	if !errors.As(err, &re) {
		t.Fatalf("%s: err = %v, want a *RuleError", what, err)
	}
	if re.Code != code {
		t.Errorf("%s: code = %q, want %q", what, re.Code, code)
	}
}

func TestStartNeedsTheHost(t *testing.T) {
	_, _, err := StartInRoom(nil, "p2", "p1", fourMembers(), seeded(1))
	wantRuleError(t, err, protocol.CodeNotHost, "start by a non-host")
}

func TestStartNeedsTwoConnectedPlayers(t *testing.T) {
	_, _, err := StartInRoom(nil, "p1", "p1", []Member{{ID: "p1", Name: "Ana", Connected: true}}, seeded(1))
	wantRuleError(t, err, protocol.CodeTooFewPlayers, "host alone")

	members := []Member{
		{ID: "p1", Name: "Ana", Connected: true},
		{ID: "p2", Name: "Bo", Connected: false},
		{ID: "p3", Name: "Cem", Connected: false},
	}
	_, _, err = StartInRoom(nil, "p1", "p1", members, seeded(1))
	wantRuleError(t, err, protocol.CodeTooFewPlayers, "one connected member")
}

func TestStartLeavesDisconnectedMembersOut(t *testing.T) {
	members := fourMembers()
	members[2].Connected = false
	g, _, err := StartInRoom(nil, "p1", "p1", members, seeded(1))
	if err != nil {
		t.Fatalf("StartInRoom: %v", err)
	}
	if g.Has("p3") {
		t.Error("a member disconnected at start is in the game")
	}
	for _, id := range []string{"p1", "p2", "p4"} {
		if !g.Has(id) {
			t.Errorf("connected member %s is not in the game", id)
		}
	}
}

func TestStartRefusesWhileAGameIsRunning(t *testing.T) {
	g, _, err := StartInRoom(nil, "p1", "p1", fourMembers(), seeded(1))
	if err != nil {
		t.Fatalf("StartInRoom: %v", err)
	}
	_, _, err = StartInRoom(g, "p1", "p1", fourMembers(), seeded(1))
	wantRuleError(t, err, protocol.CodeGameInProgress, "second start")
}

func TestStartAfterTheGameEnded(t *testing.T) {
	g, _, err := StartInRoom(nil, "p1", "p1", fourMembers(), seeded(1))
	if err != nil {
		t.Fatalf("StartInRoom: %v", err)
	}
	g.phase = ended
	g2, _, err := StartInRoom(g, "p1", "p1", fourMembers(), seeded(2))
	if err != nil {
		t.Fatalf("start after end: %v", err)
	}
	if g2 == g || g2.Done() {
		t.Error("a new game did not start fresh after the old one ended")
	}
}

func TestRecipientsAreTheConnectedPlayers(t *testing.T) {
	members := fourMembers()
	members[3].Connected = false
	g, _, err := StartInRoom(nil, "p1", "p1", members, seeded(1))
	if err != nil {
		t.Fatalf("StartInRoom: %v", err)
	}
	got := g.Recipients()
	want := []string{"p1", "p2", "p3"}
	if len(got) != len(want) {
		t.Fatalf("Recipients() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Recipients() = %v, want %v (seat order)", got, want)
		}
	}
}
