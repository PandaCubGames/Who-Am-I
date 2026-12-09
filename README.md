# Who Am I

**A network server for the "Who Am I?" party game.**

`Who-Am-I` is a game server, written in Go, for playing "Who Am I?" over the network: each player is assigned a secret identity that everyone can see except themselves, and takes turns asking yes/no questions to work out who they are. Clients connect over WebSocket, so browsers, mobile apps and desktop clients can all play together.

> **Status: early development.** The project is just getting started. There's no playable server yet, and the features below are the plan, not what exists today.

## Planned features

- **Rooms:** create a room, share its code, and friends join from any client.
- **Server-authoritative play:** the server assigns identities, keeps the turn order and validates every move. Your own identity is never sent to your client until the game reveals it.
- **WebSocket + JSON protocol:** one versioned message protocol for every kind of client.
- **One file, nothing to install:** each release is a single self-contained static executable.
  - Linux (x86_64, aarch64)
  - macOS (Intel, Apple Silicon)
  - Windows (x86_64)
- **No external services:** no database, no message broker — run the binary and play.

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
