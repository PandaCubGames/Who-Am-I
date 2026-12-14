// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package server

import (
	"regexp"
	"testing"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
	"github.com/PandaCubGames/Who-Am-I/web"
)

// knownTypes is every message type protocol v1 defines, from the
// protocol package's own constants.
var knownTypes = map[string]bool{
	protocol.TypeHello:         true,
	protocol.TypeError:         true,
	protocol.TypeCreateRoom:    true,
	protocol.TypeJoinRoom:      true,
	protocol.TypeFindRooms:     true,
	protocol.TypeRoomJoined:    true,
	protocol.TypeRoomUpdate:    true,
	protocol.TypeRooms:         true,
	protocol.TypeStartGame:     true,
	protocol.TypePickIdentity:  true,
	protocol.TypeAsk:           true,
	protocol.TypeVote:          true,
	protocol.TypeGuess:         true,
	protocol.TypePickFor:       true,
	protocol.TypeGameStarted:   true,
	protocol.TypeQuestionAsked: true,
	protocol.TypeVotes:         true,
	protocol.TypeGuessMade:     true,
	protocol.TypeGuessResult:   true,
	protocol.TypeTurn:          true,
	protocol.TypeGameEnded:     true,
}

// TestPageSpeaksOnlyProtocolTypes is the drift guard: every message type
// the embedded page names — the keys of its dispatch table of handlers
// and every type it sends with sendMsg — must exist as a protocol.Type*
// constant, so the page cannot silently drift from the protocol.
func TestPageSpeaksOnlyProtocolTypes(t *testing.T) {
	src, err := web.Files.ReadFile("app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}

	handlerKey := regexp.MustCompile(`(?m)^  ([a-z][a-z_]*)\(d\) \{`)
	sent := regexp.MustCompile(`sendMsg\("([a-z_]+)"`)

	var found []string
	for _, m := range handlerKey.FindAllStringSubmatch(string(src), -1) {
		found = append(found, m[1])
	}
	handlers := len(found)
	for _, m := range sent.FindAllStringSubmatch(string(src), -1) {
		found = append(found, m[1])
	}

	// The page must actually name types on both sides, or the regexes
	// have drifted from the page and guard nothing.
	if handlers == 0 {
		t.Fatal("found no dispatch-table handlers in app.js; the drift guard's pattern no longer matches the page")
	}
	if len(found) == handlers {
		t.Fatal("found no sendMsg calls in app.js; the drift guard's pattern no longer matches the page")
	}

	for _, typ := range found {
		if !knownTypes[typ] {
			t.Errorf("app.js names message type %q, which is no protocol.Type* constant", typ)
		}
	}
}
