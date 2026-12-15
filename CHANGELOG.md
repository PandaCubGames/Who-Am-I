# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Project rules (`AGENTS.md`, imported by `CLAUDE.md`): branch-per-change workflow, owner-only merges, SemVer, testing rules, open source hygiene.
- Project overview: a Go server for the "Who Am I?" party game, WebSocket + versioned JSON protocol, server-authoritative state, rooms, single static binary, no external services.
- Commitizen (`.cz.toml`) and pre-commit hooks (`.pre-commit-config.yaml`): Conventional Commits, `gofmt` and `go vet` checks, secret scanning (gitleaks, private-key and large-file hooks), no commits to `main`.
- License: GPL-3.0-or-later (`LICENSE`, SPDX headers), license rules for dependencies and game content, and `ATTRIBUTION.md`.
- `README.md` and `CONTRIBUTING.md`.
- CI: GitHub Actions workflow that checks every commit merged to `main` (and PR titles) against Conventional Commits.
- CI: a secret-scan workflow (`.github/workflows/secret-scan.yml`) runs Gitleaks, at the version the pre-commit hook pins, over every commit in a pull request and every push to `main`, with findings redacted in the log.
- `VERSION` file and this changelog.
- OpenSpec workflow: generated skills for Claude Code (`.claude/skills/`) and Codex (`.agents/skills/`), `/opsx:*` commands, `openspec/` config with the testing rules, and the `spec-writer` / `spec-implementer` subagent roles for both tools.
- Codex setup guide (`docs/codex-setup.md`).
- `scripts/setup-dev.sh`: installs Go tooling checks, OpenSpec, Commitizen and pre-commit at the pinned versions and enables the hooks.
- CI: a PR-labels workflow (`.github/workflows/pr-issue-labels.yml`) copies the labels of the issues a pull request closes onto the PR, so it carries the same type label as its issue (`needs-info` and `spec-ready` aren't copied).
- Go module scaffold (`go.mod`) and the `cmd/whoami-server` entry point stub.
- Agent rule: every new spec (OpenSpec change) is tracked as a GitHub issue, opened on the owner's approval and closed by the implementing PR.
- Agent rule: work picked up from an existing GitHub issue starts with an OpenSpec proposal that names the issue; implementation waits for the owner's approval.
- The WebSocket foundation (OpenSpec change `add-websocket-foundation`, issue #1): the `whoami-server` binary serves `/ws` and `/healthz` on a configurable `-addr` (default `:8080`), with graceful shutdown on SIGINT/SIGTERM.
- Message protocol v1: every message is a `{v, type, data}` JSON envelope; the server greets each connection with `hello` (protocol and server version) and answers invalid messages with `error` codes (`bad_message`, `unsupported_protocol`, `unknown_type`) without dropping the connection.
- Connection lifecycle: any origin may connect, ping/pong keepalive drops dead clients, a 64 KiB message limit bounds memory, and shutdown closes clients with close status 1001.
- Dependency: `github.com/coder/websocket` (ISC); the Go minimum moved to 1.26 with it.
- CI: an issue-triage GitHub Action (OpenSpec change `add-issue-triage-action`, issue #3) — Claude reads every issue the owner opens and the owner's answers on it (owner only: anyone else's issue or comment is skipped), asks for what an OpenSpec proposal still needs, and toggles the `needs-info` / `spec-ready` labels. It requires the `ANTHROPIC_API_KEY` Actions secret (name only in the repository).
- CI: the issue-triage bot also gives every issue a type label (`bug`, `enhancement`, `documentation` or `question`) when it has none, so every issue carries a label.
- CI: the issue-triage bot signs in to the Claude API with Anthropic Workload Identity Federation (GitHub OIDC, `id-token: write`) instead of the `ANTHROPIC_API_KEY` secret; the federation IDs live in Actions variables.
- CI: a manual issue-triage run can tick `debug` to print Claude's full output, including API errors, in that run's log; every other run keeps the output hidden.
- CI: the PR-labels workflow runs on `pull_request` instead of `pull_request_target`, which GitHub blocks by default in public repositories, so it actually runs (issue #15). Fork PRs are skipped.
- Rooms and the lobby (OpenSpec change `add-rooms-lobby`, issue #5): `create_room` makes a room with a unique 4-letter code and an optional password, `find_rooms` lists rooms by code or name (newest first, at most 50, never the password), and `join_room` seats a player by code. The joiner gets `room_joined`; everyone else gets `room_update` with the whole roster in seat order and the host marked. The creator hosts; when the host leaves the lobby, the longest-seated member takes over. A player who disconnects in the lobby is removed (their name is free again); a room with no members expires after two hours. New protocol v1 error codes: `room_not_found`, `bad_password`, `name_taken`, `already_in_room` — all additive, `hello` and `error` are unchanged.
- Gameplay (OpenSpec change `add-game-mechanics`, issue #4): the host starts a game with `start_game` (at least two connected players; members who are disconnected at start or join mid-game wait for the next game). Each player is randomly given one other player to pick an identity for (`pick_for`/`pick_identity`, a single random cycle, nobody picks their own). `game_started` shows every identity except the recipient's. Players take turns in seat order: `ask` a yes/no question that everyone else answers with `vote` (`yes`/`no`/`not_sure`), or `guess` their identity, judged `yes`/`no` by the others — right on a strict majority of the votes cast, a tie is wrong. A right guess reveals the identity to the guesser alone (`guess_result`), who then only votes. The game ends when every connected player has guessed right (`game_ended`). A player who disconnects mid-game keeps their seat and is skipped (turns and votes); fewer than two connected players ends the game, and when a game ends, disconnected seats are cleared. New protocol v1 error codes: `not_host`, `too_few_players`, `game_in_progress`, `not_your_turn`, `bad_vote`, `no_game` — all additive, `hello` and `error` are unchanged.
- The bundled web client (OpenSpec change `add-web-client`, issue #8): a static page in `web/` (plain HTML, CSS and vanilla JavaScript, no build step) is embedded into the server binary with `go:embed` and served at `/` — the lobby (create, find and join rooms), the waiting room, the game table with every card but your own, voting, asking and guessing, per-player history rebuilt from the message stream, and a connection chip. Served by the game server it connects to `/ws` on its own origin; served from anywhere else it asks for a server address and remembers it. AGENTS.md §0 now carves out exactly this one bundled reference client from "clients live in their own repositories".
- CI: a Pages workflow (`.github/workflows/pages.yml`) deploys `web/` to GitHub Pages on every push to `main` that touches it (first-party actions, SHA-pinned, minimal permissions). The owner enables Pages once: Settings → Pages → Source: GitHub Actions.
- A Docker image (OpenSpec change `add-docker-image`, issue #23): a multi-stage `Dockerfile` cross-compiles the static server binary (version baked in from `VERSION`) and ships it from distroless, non-root, for `linux/amd64` and `linux/arm64`.
- CI: a Docker workflow (`.github/workflows/docker-image.yml`) builds the image on every push to `main`, smoke-tests `GET /healthz`, and publishes `ghcr.io/pandacubgames/who-am-i:latest` and `:<commit sha>` with the job's own token — no new secrets, no third-party actions.

### Fixed
- The bundled web client now follows the approved design mockup's design language — lavender page, white rounded cards, indigo buttons, pill chips, 44px touch targets, and the mockup's fonts (Space Grotesk, Inter, JetBrains Mono) loaded non-blocking from Google Fonts with system fallbacks (#26).
- The connection chip now shows the protocol and server versions from `hello` ("Connected · protocol v1 · server 0.1.0") in the mockup's chip colors — green connected, amber connecting, red disconnected (#26).
- The waiting room now matches the mockup — the room code as a mono indigo pill, a two-column player grid with roles — and both the waiting room and the game table offer a Leave button, which closes the connection (no protocol message) and returns to a fresh lobby (#26).
- The game screen now seats the players around a drawn round table — each seat a tilted identity card over a colored avatar and a clickable name pill, your own seat at the bottom — with the latest question and its result in the middle of the table (#26).
- The current player is now marked by the mockup's orange ring around their avatar and an orange "Your turn" / "<name> is asking" pill next to the room title, replacing the blue ring — and a turn change no longer wipes the last result from the middle of the table (#26).
- Voting now happens in the mockup's orange "Your vote" panel: the question or guess in large text, the asker's visible card named ("You can see Ana's card: … Answer for them."), and big green Yes, red No and neutral Not sure buttons; a guess offers only Yes and No (#26).
