# Proposal

> Answers #8. The issue already exists, so no new one is opened (AGENTS.md, "Work on an issue starts with a proposal"). Depends on rooms (#5) and the game endpoints (#4), both merged, so implementation starts once the owner approves this proposal.

## Why

The server speaks protocol v1, but there is no way to play it without writing a client first. Issue #8 asks for a browser page that connects to `/ws`, so the game can be played and tested from any browser — and issue #23's answers put the same page inside the Docker image, next to GitHub Pages hosting.

## What Changes

- **A rule change first:** AGENTS.md §0 says clients live in their own repositories. The owner's issues #8 and #23 put this web page in this repository, so this change amends §0 to carve out one bundled reference client (the web page), updating README and CONTRIBUTING in the same branch as §0's summary rule requires. Everything else in §0 stands.
- Add `web/`: a static page — plain HTML, CSS and vanilla JavaScript, no build step, no dependencies, GPL-3.0-or-later like the code — with the issue's screens: lobby (enter a name, create a room or join by 4-letter code), waiting room (the code to share, the roster, the host's start button), the game table (identity cards with your own showing "?", the turn ring, the latest question, yes/no/not-sure voting, ask-or-guess on your turn), per-player history, and a connection status chip.
- Embed `web/` into the server binary with `go:embed` and serve it at `/` (AGENTS.md §0, single-file distribution; `/ws` and `/healthz` are untouched). The Docker image (#23) then carries the page with no extra step.
- Add a GitHub Pages workflow deploying `web/` on every push to `main`, under the §8 workflow-security rules, to the repository's default Pages domain only (the owner's answer on PR #25: no custom domain). The page served from Pages asks for the server address and connects with `wss://`; served by the server itself, it uses its own origin; and a `server` query parameter overrides both, so the owner can send personalized links that point the page at a local server (the owner's answer on PR #25).
- **Out of scope:** reconnecting with a kept seat (the issue mentions it; it needs the server-side reconnect change, still its own future issue — until then the page shows a plain disconnected state), native or terminal clients, accounts, and any gameplay rule.

## Capabilities

### New Capabilities
- `web-client`: the bundled browser page — how the server serves it, its screens, what it does with each protocol v1 message, and its connection behavior.

### Modified Capabilities

_None._ The protocol and game rules are consumed, not changed.

## Impact

- **Code:** new `web/` static files; a small `internal/server` addition serving the embedded files at `/`; a new Pages workflow; AGENTS.md/README/CONTRIBUTING rule edit.
- **APIs:** none added to the protocol; the page is a consumer of `hello`, the rooms messages (#5) and the game messages (#4).
- **Dependencies:** none. No npm, no framework, no build step.
- **Systems:** GitHub Pages serves the page from this repository.
