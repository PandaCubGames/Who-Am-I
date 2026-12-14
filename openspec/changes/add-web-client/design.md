# Design

## Context

See `proposal.md` — Why. The page consumes three specced message families: the v1 envelope with `hello`/`error` (merged), rooms (#5, `add-rooms-lobby`) and gameplay (#4, `add-game-mechanics`); both of those changes must merge before this one is implemented, because the page is their first real client. Issue #8 fixes the screens and the hosting (GitHub Pages and, via #23, the Docker image); the mockup's message names were placeholders, the specced names are authoritative. Constraints: GPL-compatible content only, workflow security per AGENTS.md §8, and §0's single-file distribution.

## Goals / Non-Goals

**Goals**
- A browser can play a full game against the real server: create or join a room, wait in the lobby, pick an identity, ask, vote, guess, see the end.
- The page works identically embedded in the binary and on GitHub Pages.
- Zero toolchain: editing `web/` and reloading is the whole development loop.

**Non-Goals**
- Reconnect with a kept seat (needs the server-side reconnect issue; until then a dropped connection shows a plain "disconnected — reload to rejoin with a new seat" state).
- Frameworks, bundlers, npm, TypeScript; mobile-native anything; accounts or persistence.
- Spectating, sounds, animations beyond the turn indicator.

## Decisions

1. **Plain static files, one page.** `web/index.html`, `web/app.js`, `web/style.css` (and a license header in each). Vanilla JS keeps the GPL story trivial, the review surface small and the embed cheap. Screens are sections toggled by a tiny state machine keyed on the server's messages — the server is authoritative, the page only renders what it was sent.
2. **Served by the server at `/` via `go:embed`.** A `//go:embed` filesystem in `internal/server` behind `http.FileServerFS`, registered at `/`; `/ws` and `/healthz` keep their routes (`net/http` routing prefers the more specific pattern). The binary stays single-file (§0) and the Docker image (#23) inherits the page for free.
3. **Server address: a `?server=` link first, then same origin, asked-for otherwise.** A `server` query parameter (e.g. `https://pandacubgames.github.io/Who-Am-I/?server=192.168.0.5:8080`) wins and is remembered, so the owner can send personalized links that point the Pages copy at a local server (the owner's answer on PR #25). Without it the page computes `ws(s)://<its own origin>/ws`; when that handshake cannot work (the page is on Pages) or fails, the lobby shows a server-address field, remembered in `localStorage`. `wss://` against the TLS proxy from the issue, `ws://` for localhost-style hosts.
4. **Message handling is a dispatch table.** One handler per server type (`hello`, `room_joined`, `room_update`, `rooms`, `pick_for`, `game_started`, `question_asked`, `votes`, `guess_made`, `guess_result`, `turn`, `game_ended`, `error`); unknown types are ignored, so the page tolerates servers that are newer than it — the mirror of the server's `unknown_type` tolerance.
5. **History is rebuilt from the stream.** The per-player history panels aggregate `question_asked`/`votes`/`guess_made`/`guess_result` client-side, exactly the property the gameplay change's e2e test asserts; nothing extra is asked of the server.
6. **Pages deployment with GitHub's own actions, SHA-pinned.** `actions/upload-pages-artifact` + `actions/deploy-pages` on push to `main` (paths filter on `web/`), `permissions: pages: write, id-token: write, contents: read`, concurrency group `pages`. First-party actions, pinned like checkout is today.
7. **Go tests cover the server side; the page itself is checked by hand.** `httptest` tests assert `/` serves the embedded page (200, HTML, the app's marker), that `/ws` and `/healthz` still answer, and that every message type named in `app.js`'s dispatch table exists in `internal/protocol` (a light drift guard reading the embedded file). The repository deliberately has no JS test toolchain; the manual browser pass is a recorded task, like the manual checks of earlier changes.

## Risks / Trade-offs

- [Vanilla JS grows gnarly as the game grows] → the page is a reference client; if it outgrows itself, a framework client belongs in its own repository, as §0 originally wanted.
- [No JS tests] → the server-side contract is Go-tested and the gameplay e2e already simulates clients; the page renders state it is sent. Accepted for a reference client; revisit if page bugs recur.
- [Pages copy can lag the image copy] → both deploy from the same `main` commit; a user on an old Pages tab meets `unsupported_protocol`/`unknown_type` politely by design.
- [Rule carve-out weakens "server only"] → scoped to exactly one bundled reference client, written into §0.

## Migration Plan

Additive; nothing to migrate. Rollback is reverting the merge (the Pages site then redeploys without… the page, i.e. the owner disables Pages). Clients and the protocol are unaffected.

## Open Questions

_None — answered by the owner on PR #25:_

1. **Pages URL:** the repository's default Pages domain only (`pandacubgames.github.io/Who-Am-I`), no custom domain; and the page takes a `server` query parameter so personalized links can point it at local servers — see decision 3.
