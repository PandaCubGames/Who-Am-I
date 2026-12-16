// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
	"github.com/PandaCubGames/Who-Am-I/web"
)

// pageFile reads one of the embedded page files as a string.
func pageFile(t *testing.T, name string) string {
	t.Helper()
	src, err := web.Files.ReadFile(name)
	if err != nil {
		t.Fatalf("read embedded %s: %v", name, err)
	}
	return string(src)
}

// handlerBody returns the lines of one dispatch-table handler in src:
// from the line "  <name>(d) {" through the next line that is exactly
// "  },".
func handlerBody(t *testing.T, src, name string) string {
	t.Helper()
	lines := strings.Split(src, "\n")
	start := -1
	for i, line := range lines {
		if line == "  "+name+"(d) {" {
			start = i
			break
		}
	}
	if start == -1 {
		t.Fatalf("handler %q not found in app.js", name)
	}
	for i := start + 1; i < len(lines); i++ {
		if lines[i] == "  }," {
			return strings.Join(lines[start:i+1], "\n")
		}
	}
	t.Fatalf("handler %q in app.js has no closing \"  },\" line", name)
	return ""
}

// functionBody returns the lines of one top-level function in src: from
// the first line starting with "function <name>(" through the next line
// that is exactly "}".
func functionBody(t *testing.T, src, name string) string {
	t.Helper()
	lines := strings.Split(src, "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "function "+name+"(") {
			start = i
			break
		}
	}
	if start == -1 {
		t.Fatalf("function %q not found in app.js", name)
	}
	for i := start + 1; i < len(lines); i++ {
		if lines[i] == "}" {
			return strings.Join(lines[start:i+1], "\n")
		}
	}
	t.Fatalf("function %q in app.js has no closing \"}\" line", name)
	return ""
}

// TestPageScriptFindsItsElements is a guard: every element id the page's
// script looks up must exist in the markup, so a renamed id cannot
// silently break a screen.
func TestPageScriptFindsItsElements(t *testing.T) {
	js := pageFile(t, "app.js")
	html := pageFile(t, "index.html")

	ids := map[string]bool{}
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`\$\("([a-z][a-z0-9-]*)"\)`),
		regexp.MustCompile(`fieldError\("([a-z][a-z0-9-]*)"`),
	} {
		for _, m := range re.FindAllStringSubmatch(js, -1) {
			ids[m[1]] = true
		}
	}

	if len(ids) < 10 {
		t.Fatalf("found only %d element ids in app.js; the guard's patterns no longer match the page", len(ids))
	}
	for id := range ids {
		if !strings.Contains(html, `id="`+id+`"`) {
			t.Errorf("app.js reads element %q, but index.html has no id=%q", id, id)
		}
	}
}

// TestPageLoadsTheMockupFonts pins the Google Fonts stylesheet link: the
// mockup's three families, display=swap, and the non-blocking
// media="print" + onload swap, placed before style.css.
func TestPageLoadsTheMockupFonts(t *testing.T) {
	html := pageFile(t, "index.html")
	for _, want := range []string{
		`href="https://fonts.googleapis.com/css2?`,
		"family=Inter",
		"family=Space+Grotesk",
		"family=JetBrains+Mono",
		"display=swap",
		`media="print"`,
		`onload="this.media='all'"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("index.html does not contain %q", want)
		}
	}
	fonts := strings.Index(html, `href="https://fonts.googleapis.com/css2?`)
	css := strings.Index(html, `href="style.css"`)
	if css == -1 {
		t.Fatal(`index.html does not link href="style.css"`)
	}
	if fonts == -1 || fonts >= css {
		t.Errorf("the fonts link (index %d) must come before the style.css link (index %d)", fonts, css)
	}
}

// TestPageFontStacksFallBack pins the three font stacks: each names the
// web font first and ends in a system fallback, so the page renders when
// Google Fonts cannot be reached.
func TestPageFontStacksFallBack(t *testing.T) {
	css := pageFile(t, "style.css")
	for _, re := range []string{
		`--font-head:\s*"Space Grotesk",[^;]*sans-serif;`,
		`--font-body:\s*Inter,[^;]*sans-serif;`,
		`--font-mono:\s*"JetBrains Mono",[^;]*monospace;`,
	} {
		if !regexp.MustCompile(re).MatchString(css) {
			t.Errorf("style.css does not match %s", re)
		}
	}
}

// TestPageCarriesTheDesignTokens pins the mockup's palette and the touch
// target size.
func TestPageCarriesTheDesignTokens(t *testing.T) {
	css := strings.ToLower(pageFile(t, "style.css"))
	for _, want := range []string{
		"#f4f5fa", // page background
		"#4f46e5", // indigo primary
		"#ea7a1f", // turn orange
		"#1e7a46", // yes green
		"#b42318", // no red
		"min-height: 44px",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css does not contain %q", want)
		}
	}
}

// TestPageLoadsNothingElseExternal is a guard: apart from Google Fonts,
// the page loads nothing from another host.
func TestPageLoadsNothingElseExternal(t *testing.T) {
	urlRE := regexp.MustCompile(`https?://[^\s"'()<>]+`)
	for _, name := range []string{"index.html", "style.css", "app.js"} {
		src := pageFile(t, name)
		for _, raw := range urlRE.FindAllString(src, -1) {
			u, err := url.Parse(raw)
			if err != nil {
				t.Errorf("%s holds an unparseable URL %q: %v", name, raw, err)
				continue
			}
			if u.Host != "fonts.googleapis.com" && u.Host != "fonts.gstatic.com" {
				t.Errorf("%s loads from %q; only the Google Fonts hosts are allowed", name, raw)
			}
		}
		for _, bad := range []string{`src="//`, `href="//`} {
			if strings.Contains(src, bad) {
				t.Errorf("%s contains a scheme-relative URL (%s)", name, bad)
			}
		}
	}
}

// TestPageChipShowsBothVersions pins the chip's text and colors: the
// hello handler writes both versions, and each state has its fill.
func TestPageChipShowsBothVersions(t *testing.T) {
	hello := handlerBody(t, pageFile(t, "app.js"), "hello")
	for _, want := range []string{"d.protocol", "d.server", `"Connected · protocol v"`} {
		if !strings.Contains(hello, want) {
			t.Errorf("the hello handler does not contain %q", want)
		}
	}
	css := pageFile(t, "style.css")
	for state, fill := range map[string]string{
		"connected":    "--ok-fill",
		"connecting":   "--warn-fill",
		"disconnected": "--bad-fill",
	} {
		re := `(?s)\.chip\[data-state="` + state + `"\]\s*\{[^}]*var\(` + fill + `\)`
		if !regexp.MustCompile(re).MatchString(css) {
			t.Errorf("style.css does not match %s", re)
		}
	}
}

// TestPageOffersLeaveButtons pins the two Leave buttons and that the
// script wires them.
func TestPageOffersLeaveButtons(t *testing.T) {
	html := pageFile(t, "index.html")
	js := pageFile(t, "app.js")
	for _, want := range []string{`id="leave-room-button"`, `id="leave-game-button"`} {
		if !strings.Contains(html, want) {
			t.Errorf("index.html does not contain %q", want)
		}
	}
	for _, want := range []string{`$("leave-room-button")`, `$("leave-game-button")`} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js does not contain %q", want)
		}
	}
}

// TestPageLeaveSendsNoMessage pins how leaving works: close the socket,
// reconnect to the same server, send nothing — and the connection's
// listeners ignore a socket that is no longer current.
func TestPageLeaveSendsNoMessage(t *testing.T) {
	js := pageFile(t, "app.js")
	leave := functionBody(t, js, "leaveRoom")
	for _, want := range []string{".close(1000)", "connect(state.url)"} {
		if !strings.Contains(leave, want) {
			t.Errorf("leaveRoom does not contain %q", want)
		}
	}
	if strings.Contains(leave, "sendMsg(") {
		t.Error("leaveRoom sends a message; leaving must only close the socket")
	}
	if !strings.Contains(functionBody(t, js, "connect"), "ws !== state.ws") {
		t.Error("connect's listeners do not ignore a socket that is no longer current")
	}
}

// TestPageDrawsTheRoundTable pins the table markup and the geometry
// helpers the seats hang on.
func TestPageDrawsTheRoundTable(t *testing.T) {
	html := pageFile(t, "index.html")
	for _, want := range []string{
		`id="table"`, `class="table-top"`, `id="table-center"`,
		`id="table-title"`, `id="table-question"`, `id="table-answer"`, `id="seats"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("index.html does not contain %q", want)
		}
	}
	if strings.Contains(html, `id="cards"`) {
		t.Error("index.html still holds the old flat card row (id=\"cards\")")
	}
	js := pageFile(t, "app.js")
	for _, want := range []string{"function seatPosition(j, n)", "function tableHeight(n)", "function setCenter("} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js does not contain %q", want)
		}
	}
	css := pageFile(t, "style.css")
	if !regexp.MustCompile(`(?s)\.table-top\s*\{[^}]*var\(--wood\)`).MatchString(css) {
		t.Error("style.css does not draw .table-top with var(--wood)")
	}
	if !strings.Contains(css, ".seat.own .seat-card") {
		t.Error("style.css does not style the own seat's card (.seat.own .seat-card)")
	}
}

// TestGameMessagesCarryWhatThePageReads pins the raw JSON keys the table,
// the vote panel and the history read from the game messages. It passes
// on today's server and guards the page's wire contract.
func TestGameMessagesCarryWhatThePageReads(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	tb := seatPlayers(t, ctx, ts, 2)
	sendMessage(t, ctx, tb.conns[0], protocol.TypeStartGame, map[string]string{})
	for _, conn := range tb.conns {
		var pick protocol.PickForData
		decodeInto(t, wantMessage(t, ctx, conn, protocol.TypePickFor), &pick)
		sendMessage(t, ctx, conn, protocol.TypePickIdentity,
			map[string]string{"identity": "identity-of-" + pick.PlayerID})
	}
	started := wantKeys(t, "game_started",
		wantMessage(t, ctx, tb.conns[0], protocol.TypeGameStarted),
		"players", "others", "turn")
	wantMessage(t, ctx, tb.conns[1], protocol.TypeGameStarted)
	var others []json.RawMessage
	if err := json.Unmarshal(started["others"], &others); err != nil || len(others) == 0 {
		t.Fatalf("game_started others: %v (%s)", err, started["others"])
	}
	wantKeys(t, "game_started others[0]", others[0], "player_id", "identity")

	// The first seat asks; the other voter sees the question.
	sendMessage(t, ctx, tb.conns[0], protocol.TypeAsk, map[string]string{"text": "Am I real?"})
	asked := wantKeys(t, "question_asked",
		wantMessage(t, ctx, tb.conns[1], protocol.TypeQuestionAsked),
		"question_id", "asker", "text")
	wantMessage(t, ctx, tb.conns[0], protocol.TypeQuestionAsked)
	var questionID string
	if err := json.Unmarshal(asked["question_id"], &questionID); err != nil {
		t.Fatalf("question_asked question_id: %v", err)
	}

	sendMessage(t, ctx, tb.conns[1], protocol.TypeVote,
		map[string]string{"question_id": questionID, "vote": "yes"})
	votes := wantKeys(t, "votes",
		wantMessage(t, ctx, tb.conns[1], protocol.TypeVotes),
		"question_id", "asker", "tally")
	wantKeys(t, "votes tally", votes["tally"], "yes", "no", "not_sure")
	wantMessage(t, ctx, tb.conns[0], protocol.TypeVotes)
	wantMessage(t, ctx, tb.conns[0], protocol.TypeTurn)
	wantMessage(t, ctx, tb.conns[1], protocol.TypeTurn)

	// The second seat guesses; the other player sees the guess.
	sendMessage(t, ctx, tb.conns[1], protocol.TypeGuess, map[string]string{"name": "Nobody at all"})
	wantKeys(t, "guess_made",
		wantMessage(t, ctx, tb.conns[0], protocol.TypeGuessMade),
		"guess_id", "player_id", "guess")
}

// TestPageMarksTheTurnInOrange pins the orange ring on the current
// player's avatar and the turn pill, and that a turn no longer clears
// the middle of the table.
func TestPageMarksTheTurnInOrange(t *testing.T) {
	css := strings.ToLower(pageFile(t, "style.css"))
	for _, re := range []string{
		`--turn:\s*#ea7a1f`,
		`(?s)\.seat\.turn \.avatar\s*\{[^}]*var\(--turn\)`,
	} {
		if !regexp.MustCompile(re).MatchString(css) {
			t.Errorf("style.css does not match %s", re)
		}
	}
	if !strings.Contains(pageFile(t, "index.html"), `id="turn-pill"`) {
		t.Error(`index.html does not contain id="turn-pill"`)
	}
	turn := functionBody(t, pageFile(t, "app.js"), "renderTurn")
	for _, want := range []string{`"Your turn"`, `" is asking"`} {
		if !strings.Contains(turn, want) {
			t.Errorf("renderTurn does not contain %q", want)
		}
	}
	for _, bad := range []string{"setCenter(", "table-center"} {
		if strings.Contains(turn, bad) {
			t.Errorf("renderTurn still writes the middle of the table (%s)", bad)
		}
	}
}

// TestPageVotePanel pins the "Your vote" panel: its markup inside
// vote-controls, the colored buttons, and the asker's-card hint texts.
func TestPageVotePanel(t *testing.T) {
	html := pageFile(t, "index.html")
	start := strings.Index(html, `id="vote-controls"`)
	end := strings.Index(html, `id="turn-controls"`)
	if start == -1 || end == -1 || start >= end {
		t.Fatalf("vote-controls (index %d) must come before turn-controls (index %d)", start, end)
	}
	for _, want := range []string{"Your vote", `id="vote-question"`, `id="vote-hint"`, `id="vote-buttons"`} {
		i := strings.Index(html, want)
		if i <= start || i >= end {
			t.Errorf("%q is not inside the vote-controls panel (index %d, panel %d..%d)", want, i, start, end)
		}
	}
	css := pageFile(t, "style.css")
	for _, re := range []string{
		`(?s)\.vote-yes\s*\{[^}]*var\(--yes\)`,
		`(?s)\.vote-no\s*\{[^}]*var\(--no\)`,
	} {
		if !regexp.MustCompile(re).MatchString(css) {
			t.Errorf("style.css does not match %s", re)
		}
	}
	if !strings.Contains(css, "min-height: 52px") {
		t.Error("style.css does not give the vote buttons min-height: 52px")
	}
	js := pageFile(t, "app.js")
	votePanel := functionBody(t, js, "renderVoteButtons")
	for _, want := range []string{`"vote-yes"`, `"vote-no"`, `"vote-not-sure"`} {
		if !strings.Contains(votePanel, want) {
			t.Errorf("renderVoteButtons does not contain %q", want)
		}
	}
	for _, want := range []string{`'s card: `, `. Answer for them.`, `. Is the guess right?`} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js does not contain %q", want)
		}
	}
}

// TestPageHistoryIsAlwaysVisible pins the history section: tabs and a
// detail box in the markup, no Close button, and the table's name pills
// selecting a tab.
func TestPageHistoryIsAlwaysVisible(t *testing.T) {
	html := pageFile(t, "index.html")
	for _, want := range []string{
		`<section id="history">`, "Question history",
		`id="history-tabs"`, `id="history-detail"`, `id="history-count"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("index.html does not contain %q", want)
		}
	}
	if strings.Contains(html, "history-close") {
		t.Error("index.html still holds the old Close button (history-close)")
	}
	js := pageFile(t, "app.js")
	for _, want := range []string{"function selectHistory(playerID, fromTable)", "function renderHistory()"} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js does not contain %q", want)
		}
	}
	for _, bad := range []string{"history-close", "function showHistory"} {
		if strings.Contains(js, bad) {
			t.Errorf("app.js still contains %q", bad)
		}
	}
	if !strings.Contains(functionBody(t, js, "renderCards"), "selectHistory(") {
		t.Error("renderCards' name pills do not select a history tab")
	}
	if !regexp.MustCompile(`(?s)\.history-tab\.selected\s*\{[^}]*var\(--primary\)`).MatchString(pageFile(t, "style.css")) {
		t.Error("style.css does not highlight the selected history tab with var(--primary)")
	}
}

// TestPageDropsStalePasswords pins the P1 review fix on PR #27: a reset
// session clears both password fields, and joining a public room from
// the list never carries a previously typed password.
func TestPageDropsStalePasswords(t *testing.T) {
	js := pageFile(t, "app.js")
	reset := functionBody(t, js, "resetSession")
	for _, want := range []string{`$("join-password").value = ""`, `$("create-password").value = ""`} {
		if !strings.Contains(reset, want) {
			t.Errorf("resetSession does not contain %q", want)
		}
	}
	list := functionBody(t, js, "renderRoomList")
	if !strings.Contains(list, `$("join-password").value = ""`) {
		t.Error("renderRoomList does not clear join-password before joining a public room from the list")
	}
}

// TestPageClearsTheOldGameUI pins the review fix: a reset session and a
// new game's identity picking both clear the rendered seats, history and
// table center, so the previous room's identities cannot linger.
func TestPageClearsTheOldGameUI(t *testing.T) {
	js := pageFile(t, "app.js")
	reset := functionBody(t, js, "resetSession")
	pick := handlerBody(t, js, "pick_for")
	for _, src := range []struct{ name, body string }{{"resetSession", reset}, {"the pick_for handler", pick}} {
		if !strings.Contains(src.body, "clearGameUI()") {
			t.Errorf("%s does not clear the rendered game UI (clearGameUI())", src.name)
		}
	}
	clear := functionBody(t, js, "clearGameUI")
	for _, want := range []string{`$("seats")`, `$("history-tabs")`, `$("history-list")`, `$("history-title")`, `$("history-count")`, "setCenter("} {
		if !strings.Contains(clear, want) {
			t.Errorf("clearGameUI does not touch %s", want)
		}
	}
}

// TestPageConfirmsLeaveWhilePicking pins the review fix: the Leave
// confirmation also guards the picking phase, when the server already
// treats the game as running but game_started has not arrived yet.
func TestPageConfirmsLeaveWhilePicking(t *testing.T) {
	js := pageFile(t, "app.js")
	leave := functionBody(t, js, "leaveRoom")
	if !strings.Contains(leave, "state.picking") || !strings.Contains(leave, "confirm(") {
		t.Error("leaveRoom's confirmation does not cover the picking phase (state.picking)")
	}
	if !strings.Contains(handlerBody(t, js, "pick_for"), "state.picking = true") {
		t.Error("the pick_for handler does not set state.picking")
	}
	if !strings.Contains(handlerBody(t, js, "game_started"), "state.picking = false") {
		t.Error("the game_started handler does not clear state.picking")
	}
}

// TestPageTableKeepsItsHeightWhilePicking pins the review fix: the table
// has a minimum height before any seat renders, so the identity prompt
// cannot collapse over the heading.
func TestPageTableKeepsItsHeightWhilePicking(t *testing.T) {
	if !regexp.MustCompile(`(?s)#table\s*\{[^}]*min-height: 440px`).MatchString(pageFile(t, "style.css")) {
		t.Error("style.css gives #table no min-height for the picking phase")
	}
}

// TestPageWrapsLongPlayerNames pins the review fix: a name pill is bound
// to its seat's width and wraps, so a long name cannot run off a narrow
// screen or cover the table.
func TestPageWrapsLongPlayerNames(t *testing.T) {
	css := pageFile(t, "style.css")
	m := regexp.MustCompile(`(?s)\.name-pill\s*\{[^}]*\}`).FindString(css)
	if m == "" {
		t.Fatal("style.css has no .name-pill rule")
	}
	if strings.Contains(m, "nowrap") {
		t.Error(".name-pill still forbids wrapping (white-space: nowrap)")
	}
	for _, want := range []string{"max-width: 100%", "overflow-wrap"} {
		if !strings.Contains(m, want) {
			t.Errorf(".name-pill does not contain %q", want)
		}
	}
}
