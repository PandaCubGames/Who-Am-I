# Tasks

Per AGENTS.md §5: one task, one commit, hooks passing, each commit stands on its own. Per §7: every task adds the tests named in it; no existing test is changed. The rooms (#5) and gameplay (#4) changes are merged, so implementation starts as soon as the owner approves this proposal.

## 1. The rule

- [x] 1.1 Amend AGENTS.md §0 to carve out one bundled reference client (the `web/` page) from "clients live in their own repositories", and update README.md and CONTRIBUTING.md in the same commit so the three never contradict (AGENTS.md's own consistency rule). No code.

## 2. Serving the page

- [x] 2.1 Add `web/index.html`, `web/app.js`, `web/style.css` as a minimal shell (title, lobby skeleton, license headers) plus the `go:embed` filesystem in `internal/server` served at `/`. Tests through `httptest`: `GET /` answers 200 with the shell's marker; `GET /healthz` and a WebSocket dial to `/ws` behave exactly as the existing tests expect (no existing test is touched).

## 3. The page

- [x] 3.1 Lobby and waiting room: name entry, create (name + optional password) and join (code + password when listed), `find_rooms`-backed room list, error display per field, roster in seat order with disconnected members marked, host-only start button. Test: a Go `httptest` test drives the protocol side it depends on (`create_room` → `room_joined` shape the page reads); a manual browser pass against `go run` is recorded in the commit message.
- [x] 3.2 Game screens: cards from `game_started` with the own card as "?", turn marker, question/guess display, voting buttons with the vote rules, ask-and-guess controls on the own turn, tallies, `game_ended`. Manual pass: play a two-browser game against the real server; record it in the commit message.
- [x] 3.3 Per-player history and the connection chip: history rebuilt from the message stream; same-origin `/ws` by default, asked-for server address (remembered) otherwise; a closed connection shows disconnected and offers reload. Add the drift-guard Go test: every message type the page's dispatch table names exists as a `protocol.Type*` constant.
- [ ] 3.4 The `server` query parameter (the owner's answer on PR #25): a URL like `.../?server=192.168.0.5:8080` connects to that address without asking, remembers it, and falls back to the address form if it cannot connect. Checked by hand in the browser (a foreign-origin copy with `?server=` reaches the real server; the address is prefilled afterwards); recorded in the commit message.

## 4. Hosting

- [x] 4.1 Add `.github/workflows/pages.yml`: deploy `web/` to GitHub Pages on push to `main` (paths-filtered), SHA-pinned first-party actions, `permissions: pages: write, id-token: write, contents: read`, concurrency group `pages`. Verify `check-yaml` and the §8 checklist; note the owner's one-time Pages enablement in the follow-ups.

## 5. Documentation

- [x] 5.1 Update README (play in the browser: the Pages URL and the server's own `/`), AGENTS.md §8 (the new workflow), CHANGELOG.md. Verify the three docs match the page's actual behavior; hooks pass.

## Workflow follow-up

- Issue #8 already exists; the implementing PR body says `Closes #8`.
- #5 and #4 are merged, so nothing blocks this change but the owner's approval (the page is their first client).
- The owner enables GitHub Pages (Settings → Pages → GitHub Actions) once, before or after merge.
- After merge: open the Pages URL and the server's `/` and play one game in two browsers as the live check.
- Archive the change with `/opsx:archive` after the owner merges the PR.
