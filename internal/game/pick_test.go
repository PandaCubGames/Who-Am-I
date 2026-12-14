// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package game

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
)

// decodeData decodes an outgoing message's payload into out.
func decodeData(t *testing.T, msg protocol.Message, wantType string, out any) {
	t.Helper()
	if msg.Type != wantType {
		t.Fatalf("message type = %q, want %q", msg.Type, wantType)
	}
	if err := json.Unmarshal(msg.Data, out); err != nil {
		t.Fatalf("%s data does not decode: %v", wantType, err)
	}
}

// pickForTargets maps each picker to the player their pick_for names.
func pickForTargets(t *testing.T, outs []Outgoing) map[string]string {
	t.Helper()
	targets := make(map[string]string)
	for _, o := range outs {
		if o.Msg.Type != protocol.TypePickFor {
			continue
		}
		if o.To == "" {
			t.Fatal("a pick_for was broadcast instead of sent to one player")
		}
		var d protocol.PickForData
		decodeData(t, o.Msg, protocol.TypePickFor, &d)
		if _, dup := targets[o.To]; dup {
			t.Fatalf("player %s received two pick_for messages", o.To)
		}
		targets[o.To] = d.PlayerID
	}
	return targets
}

func members(n int) []Member {
	ms := make([]Member, n)
	for i := range ms {
		ms[i] = Member{ID: fmt.Sprintf("p%d", i+1), Name: fmt.Sprintf("Player %d", i+1), Connected: true}
	}
	return ms
}

func TestNobodyPicksForThemselves(t *testing.T) {
	for n := 2; n <= 8; n++ {
		for seed := int64(0); seed < 50; seed++ {
			g, outs, err := StartInRoom(nil, "p1", "p1", members(n), seeded(seed))
			if err != nil {
				t.Fatalf("n=%d seed=%d: StartInRoom: %v", n, seed, err)
			}
			targets := pickForTargets(t, outs)
			if len(targets) != n {
				t.Fatalf("n=%d seed=%d: %d pick_for messages, want %d", n, seed, len(targets), n)
			}
			pickedFor := make(map[string]int)
			for picker, target := range targets {
				if picker == target {
					t.Errorf("n=%d seed=%d: %s picks for themselves", n, seed, picker)
				}
				if !g.Has(target) {
					t.Errorf("n=%d seed=%d: pick_for names %s, who is not in the game", n, seed, target)
				}
				pickedFor[target]++
			}
			for id, count := range pickedFor {
				if count != 1 {
					t.Errorf("n=%d seed=%d: %s is picked for %d times", n, seed, id, count)
				}
			}
		}
	}
}

func TestTwoPlayersPickForEachOther(t *testing.T) {
	_, outs, err := StartInRoom(nil, "p1", "p1", members(2), seeded(7))
	if err != nil {
		t.Fatalf("StartInRoom: %v", err)
	}
	targets := pickForTargets(t, outs)
	if targets["p1"] != "p2" || targets["p2"] != "p1" {
		t.Errorf("targets = %v, want the two players picking for each other", targets)
	}
}

// startPicking starts an n-player game and returns it with each picker's
// target.
func startPicking(t *testing.T, n int, seed int64) (*Game, map[string]string) {
	t.Helper()
	g, outs, err := StartInRoom(nil, "p1", "p1", members(n), seeded(seed))
	if err != nil {
		t.Fatalf("StartInRoom: %v", err)
	}
	return g, pickForTargets(t, outs)
}

// pickAll submits "identity-of-<target>" for every player and returns the
// outgoings of the last pick, which carry the game_started messages.
func pickAll(t *testing.T, g *Game, targets map[string]string) []Outgoing {
	t.Helper()
	var last []Outgoing
	for picker, target := range targets {
		outs, err := g.Pick(picker, "identity-of-"+target)
		if err != nil {
			t.Fatalf("Pick(%s): %v", picker, err)
		}
		if len(outs) > 0 {
			last = outs
		}
	}
	return last
}

func TestLastPickStartsTheTurns(t *testing.T) {
	g, targets := startPicking(t, 4, 3)
	outs := pickAll(t, g, targets)

	started := make(map[string]protocol.GameStartedData)
	for _, o := range outs {
		if o.Msg.Type != protocol.TypeGameStarted {
			continue
		}
		var d protocol.GameStartedData
		decodeData(t, o.Msg, protocol.TypeGameStarted, &d)
		started[o.To] = d
	}
	if len(started) != 4 {
		t.Fatalf("%d game_started messages, want 4", len(started))
	}
	for to, d := range started {
		if d.Turn != "p1" {
			t.Errorf("%s's game_started names turn %q, want the first seat p1", to, d.Turn)
		}
		if len(d.Players) != 4 {
			t.Errorf("%s's game_started lists %d players, want 4", to, len(d.Players))
		}
		if len(d.Others) != 3 {
			t.Errorf("%s's game_started lists %d identities, want 3", to, len(d.Others))
		}
		for _, o := range d.Others {
			if o.PlayerID == to {
				t.Errorf("%s's game_started carries their own identity", to)
			}
			if o.Identity != "identity-of-"+o.PlayerID {
				t.Errorf("%s sees %s's identity as %q", to, o.PlayerID, o.Identity)
			}
		}
	}
}

func TestASecondPickReplacesTheFirst(t *testing.T) {
	g, targets := startPicking(t, 2, 5)
	if _, err := g.Pick("p1", "first"); err != nil {
		t.Fatalf("first pick: %v", err)
	}
	if _, err := g.Pick("p1", "second"); err != nil {
		t.Fatalf("second pick: %v", err)
	}
	outs, err := g.Pick("p2", "for-p1")
	if err != nil {
		t.Fatalf("last pick: %v", err)
	}
	for _, o := range outs {
		if o.Msg.Type != protocol.TypeGameStarted || o.To != "p2" {
			continue
		}
		var d protocol.GameStartedData
		decodeData(t, o.Msg, protocol.TypeGameStarted, &d)
		target := targets["p1"]
		for _, other := range d.Others {
			if other.PlayerID == target && other.Identity != "second" {
				t.Errorf("%s's identity = %q, want the replaced pick %q", target, other.Identity, "second")
			}
		}
		return
	}
	t.Fatal("p2 received no game_started")
}

func TestPickWhenTheGameIsPlaying(t *testing.T) {
	g, targets := startPicking(t, 3, 2)
	pickAll(t, g, targets)
	_, err := g.Pick("p1", "late")
	wantRuleError(t, err, protocol.CodeNotYourTurn, "pick after picking ended")
}
