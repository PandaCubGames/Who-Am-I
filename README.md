# Who Am I

**A network server for the "Who Am I?" party game.**

`Who-Am-I` is a game server, written in Go, for playing "Who Am I?" over the network: each player is assigned a secret identity that everyone can see except themselves, and takes turns asking yes/no questions to work out who they are. Clients connect over WebSocket, so browsers, mobile apps and desktop clients can all play together. Richer clients live in their own repositories; this one bundles exactly one reference client, a static web page in `web/` embedded into the server binary and served at `/`.

> **Status: early development.** The server runs and speaks protocol v1 on `/ws`; rooms with a lobby work, and a full game can be played: identities, turns, questions, votes and guesses — from any browser, with the bundled web client.

## Play in the browser

The server bundles a reference web client. Run the server and open its address in a browser — `http://localhost:8080/` by default — to create a room, share its 4-letter code, and play. The same page is published on GitHub Pages at <https://pandacubgames.github.io/Who-Am-I/>; served from there it asks for your server's address (connecting with `wss://`, or `ws://` for localhost) and remembers it. A link can carry the address for you: `https://pandacubgames.github.io/Who-Am-I/?server=192.168.0.5:8080` connects straight to that server, so you can send one ready-to-play link per host. If your connection drops, reload to rejoin with a new seat — seats don't survive a drop yet. The page loads its fonts from Google Fonts and falls back to system fonts when offline.

## What works today

- `whoami-server` listens on `-addr` (default `:8080`), serves WebSocket connections at `/ws` and a health check at `GET /healthz`, and shuts down gracefully on Ctrl-C.
- Every message is a versioned JSON envelope: `{"v": 1, "type": "...", "data": {...}}`. On connect the server sends `hello` with the protocol and server versions; invalid messages get an `error` reply without dropping the connection.
- Any WebSocket client can connect, from any origin — a browser, a terminal app, or anything else.
- **Rooms and a lobby:** `create_room` makes a room with a server-generated 4-letter code and an optional password, `find_rooms` finds it by code or name, and `join_room` seats you in it. Everyone in the room sees the roster in join order and who the host is; the creator hosts, and when the host leaves, the longest-seated player takes over. A player who disconnects in the lobby is removed, and a room that sits with no members for two hours is cleaned up.
- **The bundled web client:** the server serves a static page at `/` — lobby, waiting room, the game table with every card but your own, voting, asking and guessing, per-player history, a connection chip, and Leave buttons in the waiting room and at the table. No build step: `web/` is plain HTML, CSS and vanilla JavaScript, embedded into the binary with `go:embed`. Its only external resource is the optional Google Fonts stylesheet; the page works with system fonts without it.
- **The game itself:** the host sends `start_game`; each player is secretly given one other player to pick an identity for (`pick_for`/`pick_identity`), and nobody ever sees their own. Players then take turns in seat order: `ask` a yes/no question that everyone else answers with `vote` (`yes`, `no` or `not_sure`), or `guess` who they are — the others vote `yes`/`no`, and more than half of the votes cast must say yes (a tie is a no). A right guess reveals your identity to you alone, and the game ends when every connected player has guessed right. A player who disconnects mid-game is skipped until the game ends; a player who disconnects in the lobby is removed.

## Planned features

- **One file, nothing to install:** each release is a single self-contained static executable.
  - Linux (x86_64, aarch64)
  - macOS (Intel, Apple Silicon)
  - Windows (x86_64)
- **No external services:** no database, no message broker — run the binary and play.

## Run with Docker

Every commit on `main` is published as a Docker image (for x86_64 and arm64):

```sh
docker run -p 8080:8080 ghcr.io/pandacubgames/who-am-i:latest
```

The server then listens on port 8080 (`/ws` and `/healthz`). Every image is also tagged with the commit it was built from, so a specific build is `ghcr.io/pandacubgames/who-am-i:<commit sha>`.

## Building from source

You need [Go](https://go.dev/dl/) at the version in `go.mod` or newer.

```sh
git clone https://github.com/PandaCubGames/Who-Am-I.git
cd Who-Am-I
go run ./cmd/whoami-server          # run a debug build
CGO_ENABLED=0 go build ./cmd/whoami-server   # static binary
```

Prebuilt releases will be available once the first version is published. For now, only the owner changes the version manually. Release tags require explicit owner approval and working signing support; see [the release rules](CONTRIBUTING.md#versioning-and-releases).

## Contributing

Contributions are welcome! Please read [CONTRIBUTING.md](CONTRIBUTING.md) first. It covers the branch workflow, the commit message format, the automatic checks, and the licensing rules.

## License

Copyright (C) 2026 PandaCubGames

This program is free software: you can redistribute it and/or modify it under the terms of the **GNU General Public License** as published by the Free Software Foundation, either **version 3** of the License, or (at your option) any later version. See [LICENSE](LICENSE) for the full text.

Third-party game content (identity lists, category packs, etc.) is listed with its own license and attribution in [ATTRIBUTION.md](ATTRIBUTION.md).
