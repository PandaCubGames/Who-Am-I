# Design

## Context

See `proposal.md` — Why. The page is three files in `web/` (`index.html`, `style.css`, `app.js`), embedded by `web/embed.go` and served at `/` by `internal/server`. It is plain HTML, CSS and vanilla JavaScript with no build step; `app.js` keeps one `state` object, a `handlers` dispatch table keyed by server message type, and small `render*` functions that write the DOM with `textContent` only.

Three existing tests pin parts of the page, and none of them may change (AGENTS.md §7):

- `internal/server/web_test.go` — `GET /` contains the exact strings `<main id="app">` and `<title>Who Am I?</title>`; `/app.js` and `/style.css` carry `SPDX-License-Identifier: GPL-3.0-or-later`.
- `internal/server/drift_guard_test.go` — every line of `app.js` matching `^  ([a-z][a-z_]*)\(d\) \{` (two spaces, a lowercase name, `(d) {`) and every `sendMsg("...")` must name a `protocol.Type*` constant, and both kinds must occur at least once.
- `internal/server/page_contract_test.go` — the lobby payload keys the page reads; unaffected by this change.

No test reads any other element id, class or CSS rule. The approved mockup is a static design artifact with inline styles and a demo script; its message names (`room_state`, `leave_room`, `rejoin`) are placeholders, and protocol v1 in `internal/protocol` stays authoritative.

**Spec state found:** `openspec/specs/` holds only `message-protocol`, `server-lifecycle` and `websocket-connection`. The `web-client` capability exists only as the delta of the unarchived `add-web-client` change (shipped in #25). This change therefore writes **ADDED requirements only**, with names that do not collide with `add-web-client`'s eight requirements, and modifies none. That way archiving works in either order: if `add-web-client` is archived first, these requirements are appended to its spec; if this change is archived first, it creates `openspec/specs/web-client/spec.md` (its `## Purpose` is used) and `add-web-client` then adds its own requirements next to them. A MODIFIED delta would fail to archive before `add-web-client` and was rejected for that reason. The recommended order is still `add-web-client` first.

## Goals / Non-Goals

**Goals**
- The lobby, waiting room and game screens look like the mockup, at desktop width and on a phone.
- The table works for any player count the server allows (it has no maximum): no overlapping seats for 2 to 8 players, a usable layout beyond that.
- Every element id the JavaScript reads exists in the markup, enforced by a new Go test, so a renamed id cannot silently break a screen.

**Non-Goals**
- No server, protocol or message changes; no new message type, so the drift guard stays green without being touched.
- No JS test toolchain (npm, Playwright in the repository). The browser checks run from a scratch directory outside the repository and are recorded in a commit message, as in `add-web-client`.
- No animations beyond what the mockup shows; no dark mode; no localization.

## Decisions

1. **Google Fonts at runtime, non-blocking, with system fallbacks (owner decision).** `index.html` gets, before `style.css`:
   ```html
   <link rel="preconnect" href="https://fonts.googleapis.com">
   <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
   <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600;700&amp;family=Space+Grotesk:wght@500;700&amp;family=JetBrains+Mono:wght@400;600&amp;display=swap" media="print" onload="this.media='all'">
   ```
   The `media="print"` + `onload` swap keeps the stylesheet from blocking the first render: on a LAN with no internet, a plain render-blocking `<link>` could hold the page blank until the request times out, which breaks offline play. `display=swap` shows text in the fallback font until the web font arrives. Weights are the mockup's plus Inter 700 (vote buttons) and JetBrains Mono 600 (room code pill). `style.css` declares three stacks and uses only them:
   `--font-head: "Space Grotesk", system-ui, -apple-system, "Segoe UI", sans-serif;`
   `--font-body: Inter, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;`
   `--font-mono: "JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;`
   *Alternatives:* embedding the font files (`go:embed` + `@font-face`) works offline and avoids the third-party request, but adds ~300 KB of binaries and an OFL attribution entry; the owner chose the runtime link. A plain blocking link was rejected for the offline case above.

2. **Design tokens as CSS custom properties.** `:root` defines the mockup's palette once: `--page #F4F5FA`, `--ink #1B1E2B`, `--muted #4B5066`, `--line #E2E4EE`, `--input-line #C9CCDA`, `--primary #4F46E5`, `--primary-ink #312E81`, `--primary-fill #EEF0FF`, `--turn #EA7A1F`, `--turn-ink #8A3B00`, `--turn-fill #FFF1E6`, `--vote-fill #FFF8F1`, `--yes #1E7A46`, `--no #B42318`, `--ok-fill #E3F6EA`, `--ok-ink #11592F`, `--warn-fill #FFF4E5`, `--warn-ink #7A3E00`, `--bad-fill #FEE4E2`, plus the table's `--wood #8F5A2C`, `--wood-rim #5E3818`, `--wood-shadow #432711`, `--card-cream #FFF7D6`, `--card-cream-line #E8D48A`. `main` itself is the white card (`background #fff; border 1px solid var(--line); border-radius 16px; padding 28px`, 16px under 600px). **`main`'s opening tag must stay exactly `<main id="app">`** — `web_test.go` matches that string, so styling goes through the `main` element selector, never a new attribute. Buttons default to the indigo primary (`min-height: 44px; border-radius: 10px`); a `.secondary` class gives the white, `--input-line`-bordered variant used by Leave, Find rooms and Back to the room. Chips and pills use `border-radius: 999px`.

3. **Markup: keep every id that exists, add new ones, remove only `history-close` and `cards`.** No test reads either. New and restructured markup (ids in **bold** are new):
   - Header: `<h1>` and `#chip` unchanged.
   - Waiting room: `#room-code` becomes the mono indigo pill inside the heading row; `#roster` items get a name `<span>` and a `<span class="role">` reading "host", "joined" or "disconnected" (the `.host`/`.disconnected` classes stay; the `::after` texts go); buttons row `#start-button` + **`#leave-room-button`** (`.secondary`).
   - Game: heading row `#game-room-name` + **`#turn-pill`** (`hidden` until a turn is known); **`#table`** containing `<div class="table-top" aria-hidden="true"></div>`, `#table-center` (now holding **`#table-title`**, **`#table-question`**, **`#table-answer`**) and **`<ul id="seats">`**; the note "The server never sends your own identity, so your card shows a question mark until you guess right."; `#vote-controls` (now the panel: a `<span class="vote-label">Your vote</span>`, **`#vote-question`**, **`#vote-hint`**, **`#vote-buttons`**); `#turn-controls` with `#ask-form`/`#guess-form` and labels "Ask a yes or no question" / "Or make a guess"; `#pick-panel`; `<section id="history">` **without** `hidden`, holding `<h3>Question history</h3>`, a hint line, **`#history-tabs`** and **`#history-detail`** (with `#history-title`, **`#history-count`**, `#history-list`); `#game-over`; **`#leave-game-button`** (`.secondary`).
   *Alternative:* renaming ids to match the mockup's names — rejected; it buys nothing and risks breaking the JS.

4. **Seat geometry is computed in JS, positioned in CSS.** `#table` is `position: relative`; `.table-top` is the ellipse (`position: absolute; inset: 27% 20%; border-radius: 50%; background: var(--wood); border: 10px solid var(--wood-rim); box-shadow: 0 12px 0 var(--wood-shadow)`); `#table-center` is centered over it (`width: 46%; max-width: 300px`). Each seat is an `<li class="seat">` absolutely positioned with `transform: translate(-50%, -50%)` at `left`/`top` percentages from:
   ```js
   // j is the seat's offset from the own seat (0 = own), n the player count.
   function seatPosition(j, n) {
     const a = Math.PI / 2 + (j * 2 * Math.PI) / n;
     return { left: 50 + 38 * Math.cos(a), top: 50 + 34 * Math.sin(a) };
   }
   ```
   Angle π/2 is the bottom of the screen (y grows downward), so the own seat is at the bottom and the following players in seat order go clockwise on screen (bottom → left → top → right), exactly the mockup's four-seat layout. `j = (i - own + n) % n`, where `i` is the player's index in `game_started.players` and `own` the own index (0 if not found). The table height grows with the count so seats never meet: `tableHeight(n)` returns 440 for n ≤ 4, 520 for 5–6, 640 for 7–8 and `640 + 60 * (n - 8)` beyond, set as `#table`'s inline `height` in px; the CSS also gives `#table` a 440px `min-height`, so the table keeps its shape during identity picking, before any seat has rendered. Seats are 124px wide with a 60px avatar; a seat's name pill is bound to the seat's width and wraps a long name instead of running off a narrow screen; under 600px viewport width, or when n > 8 (`#table.crowded`), seats shrink to 84px with a 44px avatar and 12px card text. These numbers were checked against the worst cases (n = 5, 7, 8 at a 390px viewport, where the table is ~330px wide): horizontal neighbours stay ≥ 89px apart and vertically stacked ones ≥ 144px, more than a compact seat's 84 × ~114px. Beyond 8 players overlap is possible on a phone; the history tabs still reach every player.
   *Alternatives:* a CSS-only `rotate()`/`translate()` ring makes text rotate or needs per-count rules; fixed compass points (the mockup's) only fit four.

5. **Seat content.** Inside each seat, in order: `<span class="seat-card">` (own: dark `--ink` with white "?", or the own identity after a right guess; others: `--card-cream` with `--card-cream-line` border and their identity), rotated by `--tilt`, set inline from `[-2, 3, -3, 2][j % 4]` degrees; `<span class="avatar">` with the player's initial (`Array.from(name)[0].toUpperCase()`, so emoji and accents survive) on a fixed per-seat color; `<button type="button" class="name-pill">` with the name (own: "<name> (you)") and `aria-label="Show <name>'s question history"`. Classes on the `<li>`: `own`, `turn`, `done` (guessed right: the card gets a `--yes` outline), `away` (the room roster says `connected: false`: the seat is dimmed to 50% and the pill reads "<name> (left)"). Avatar colors are by index in `game_started.players`, so every player sees the same color for the same person: `AVATAR_COLORS = [["#4F46E5","#FFFFFF"], ["#F2B8A2","#1B1E2B"], ["#9ED9C3","#1B1E2B"], ["#F7D07A","#1B1E2B"], ["#C4B5FD","#1B1E2B"], ["#93C5FD","#1B1E2B"], ["#FDA4AF","#1B1E2B"], ["#BEF264","#1B1E2B"]]`, cycling. The first four are the mockup's; the last four are added for 5–8 players. The mockup paints your own avatar indigo; the same-color-for-everyone rule was preferred to that.

6. **The middle of the table is three lines set by one helper.** `setCenter(title, main, answer)` writes `#table-title`, `#table-question`, `#table-answer` (each with `textContent`; an empty string hides the line). Mapping: `pick_for` → ("Picking identities", "Everyone is picking identities…", ""); after the own pick → main "Waiting for the others to pick…"; `game_started` → ("Around the table", "The game is on", "You ask first" / "<name> asks first"); `question_asked` → ("<name> asks" or "You ask", "“text”", "Waiting for everyone to vote"); `votes` → ("<name> asked", "“text”", "3 yes · 1 no · 0 not sure"); `guess_made` → ("<name> guesses" or "You guess", "“guess”", "Waiting for everyone to vote"); `guess_result` → ("<name> guessed", "“guess”", "Right! (2 yes · 0 no)" or "Wrong (0 yes · 2 no)"); `game_ended` → ("Game over", the existing ending sentence, ""). The question text for `votes` comes from the open-question entry the page already keeps (`state.openQuestions`). `turn` no longer writes the center (today `renderTurn` overwrites it with "Your turn: …"), so the last result stays readable; the turn pill carries whose turn it is.

7. **Turn marker.** `.seat.turn .avatar { box-shadow: 0 0 0 3px #fff, 0 0 0 7px var(--turn); }` — the literal `#EA7A1F` lives in `--turn`, and the selector is pinned by a test. Every other avatar has `0 0 0 3px #fff`. `.seat.turn .name-pill` gets a `--turn` border. `#turn-pill` (`--turn-fill` background, `--turn-ink` text, 600 weight, pill) reads "Your turn" or "<name> is asking"; `renderTurn()` sets it and is called from `game_started` and `turn`; `pick_for` and `game_ended` hide it.

8. **Vote panel.** `renderVoteButtons(target, votes)` gains two text parameters, `renderVoteButtons(target, votes, question, hint)`: it sets `#vote-question` and `#vote-hint`, builds the buttons into `#vote-buttons` (not the whole panel), then un-hides `#vote-controls`. For a question: question "<asker> asks: “text”", hint "You can see <asker>'s card: <identity>. Answer for them." For a guess: question "<name> guesses: “guess”", hint "You can see <name>'s card: <identity>. Is the guess right?" — the issue asks to "show the guess instead" of the question; the card line stays because it is what the voter needs to judge the guess. The identity comes from `state.game.identities`; if it is missing the hint is left empty. Buttons get classes `vote-yes` (`--yes`, white, 700 18px), `vote-no` (`--no`), `vote-not-sure` (white, `--input-line` border, 600 16px); all `min-height: 52px; flex: 1 1 120px; border-radius: 12px`. The panel is `border: 2px solid var(--turn); background: var(--vote-fill); border-radius: 14px`. Click behavior is unchanged: one `sendMsg("vote", …)`, then the panel hides.

9. **History: tabs and a detail box, always visible during a game.** `state.viewing` holds the selected player id: the own id on `game_started`. `selectHistory(playerID, fromTable)` sets it, calls `renderHistory()` and, when `fromTable` is true (the click came from a name pill), scrolls `#history` into view with `scrollIntoView({ block: "nearest" })` (a no-op when it is already visible, so desktop does not jump). `renderHistory()` rebuilds `#history-tabs` (one `<button type="button" class="history-tab" role="tab">` per player in seat order: a `<span class="dot">` with the avatar color and initial, then "You" or the name; `.selected` and `aria-selected="true"` on the viewed one) and the detail box: `#history-title` "<name> (you)" or "<name> · <identity>", `#history-count` e.g. "2 questions · 1 guess", and `#history-list` items with a bold line (“question” or Guess: “guess”) over a muted line (the tally, "Right"/"Wrong", or "Votes still open"); an empty history shows "No questions yet" over "Ask one on your turn." (own) or "Waiting for their turn." `renderHistory()` runs after `game_started`, `question_asked`, `votes`, `guess_made` and `guess_result`. `game_ended` sets `state.game = null` as today, so `game_ended` first copies it to `state.lastGame`, and the history and seat helpers read `state.game || state.lastGame`; the table and history therefore stay readable after the end until the player goes back to the room or leaves. `showHistory()` and the `history-close` listener are deleted.

10. **Connection chip text.** `hello` sets "Connected · protocol v<d.protocol> · server <d.server>" (the " · server …" part is dropped if `d.server` is empty); `connect()` sets "Connecting…"; a close sets "Disconnected". Colors per `data-state`: `connected` `--ok-fill`/`--ok-ink`, `connecting` `--warn-fill`/`--warn-ink`, `disconnected` `--bad-fill`/`--no`. The mockup shows no disconnected chip; red matches its "No" color and the issue's "red/amber when down".

11. **Leave is a fresh connection, not a reload.** `connect(url)` stores `state.url`. Its listeners ignore events from a socket that is no longer current: the message listener is `(ev) => { if (ws === state.ws) handleMessage(ev); }` and the close listener starts with `if (ws !== state.ws) return;`. `leaveRoom()`:
   1. if a game is running (`state.game` is set, or `state.picking` — the server treats the picking phase between `pick_for` and `game_started` as a running game too), asks `confirm("Leave the game? Your seat stays empty until the game ends.")` and stops on Cancel;
   2. takes `old = state.ws`, sets `state.ws = null`, and calls `old.close(1000)` — no `sendMsg`;
   3. calls `resetSession()` (clears `playerID`, `room`, `pending`, `game`, `picking`, `lastGame`, `history`, `openQuestions`, `viewing`; hides `#vote-controls`, `#turn-controls`, `#pick-panel`, `#game-over`, `#turn-pill`; empties both password fields, so a room's password never travels to another room or server; empties the rendered seats, history and table center through `clearGameUI()`, which the `pick_for` of a new game also calls; clears the field errors);
   4. shows the lobby and calls `connect(state.url)`; the new `hello` sets the chip.
   The server already treats a closed connection as leaving: in the lobby the player is removed and the room re-broadcast (`TestLobbyDisconnectRemovesThePlayer`); in a game the seat is kept, marked disconnected, and skipped (`TestDisconnectMidGameIsSkipped`). Seats marked `away` (decision 5) make that visible at the table: `room_update` now also calls `renderCards()`.
   *Alternatives:* `location.reload()` — simpler, but on the Pages copy without `?server=` it lands on the server-address form instead of the lobby, and it drops the typed name. A `leave_room` message — needs a protocol change, out of scope.

12. **Tests: Go pins the static contract; a scripted browser pass checks behavior.** All new Go tests go in one new file, `internal/server/web_design_test.go`, reading the embedded files through `web.Files` like the drift guard does, plus one wire-contract test. They are listed per task in `tasks.md`. The dynamic scenarios (seat positions, panel texts, tab switching, leave) are checked with Playwright driving Chrome against `go run ./cmd/whoami-server`, from a scratch directory outside the repository, and recorded in the commit message of the check task. The repository deliberately has no JS test toolchain (`add-web-client` decision 7); this change keeps it that way.

13. **Docs follow the rule change.** AGENTS.md §0 says the bundled page has "no dependencies"; the Google Fonts link is an optional runtime resource, not a dependency, but the rule should say so, so a later reader does not take it for a violation. AGENTS.md §0, CONTRIBUTING.md and README.md get one sentence each in the same commit (AGENTS.md's consistency rule), and README notes that the page contacts Google Fonts and falls back to system fonts offline.

## Risks / Trade-offs

- [Visitors' browsers contact Google's servers, which see their IP address] → owner decision; documented in README; nothing else is loaded, and a Go test fails if any other external URL appears.
- [A slow or blocked font server delays the page] → the stylesheet is non-blocking and `display=swap`; the page is usable in system fonts immediately.
- [Dynamic behavior has no automated test in CI] → the Go tests pin every id, class hook and token the behavior hangs on, plus the payload keys the new panels read; the browser pass is scripted and repeatable. Accepted for a reference client, as in `add-web-client`.
- [More than 8 players can overlap on a phone] → the server has no player limit; layout degrades rather than breaks, and every player stays reachable from the history tabs.
- [A new helper written as `  name(d) {` at two-space indent would be picked up by the drift guard as a handler] → helpers stay top-level `function` declarations; only real handlers live in the `handlers` table, formatted as today.
- [`confirm()` is a blocking native dialog] → used only for leaving a running game, where an accidental click costs the seat for the rest of the game.

## Migration Plan

Static files only; the next server build and the next Pages deploy carry the new page. Rollback is reverting the merge. No protocol version change: the page still speaks protocol v1 and sends only the types it sends today, so servers and other clients are unaffected.

## Open Questions

_None blocking._ No existing test has to change: the pinned strings (`<main id="app">`, the title, the SPDX headers, the handler-table format, `sendMsg("…")` calls) all survive this design.
