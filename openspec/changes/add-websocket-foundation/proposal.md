# Proposal

> Tracking issue: to be opened on the owner's approval of this change (AGENTS.md, "Every new spec is tracked as a GitHub issue").

## Why

The repository has rules, tooling and a stub entry point, but no server: nothing listens, and no client can connect. Every planned feature (rooms, identities, turns) needs a running WebSocket server and an agreed message format first, so this foundation must exist before any game behavior can be specified or built.

## What Changes

- Add an HTTP server that the `whoami-server` binary starts, with the listen address configurable and a graceful shutdown on SIGINT/SIGTERM.
- Add a `/ws` WebSocket endpoint that accepts connections from any WebSocket client (browser, terminal app, or anything else).
- Add protocol version 1 of the JSON message envelope that every current and future message uses, and a `hello` message the server sends on connect announcing the protocol version.
- Add connection lifecycle handling: ping/pong keepalive, an `error` message for malformed or unsupported envelopes, and clean closes.
- No rooms, players or game logic yet — later changes build those on this foundation.

## Capabilities

### New Capabilities
- `server-lifecycle`: starting the server on a configured address and shutting it down gracefully.
- `websocket-connection`: accepting WebSocket connections on `/ws`, keeping them alive, and closing them cleanly.
- `message-protocol`: the versioned JSON envelope every message uses, the `hello` greeting, and the `error` reply to invalid messages.

### Modified Capabilities

_None — these are the project's first capabilities._

## Impact

- **Code:** `cmd/whoami-server/main.go` (stub becomes the real entry point) and new packages under `internal/` (server, protocol).
- **Dependencies:** adds one WebSocket library, `github.com/coder/websocket` (ISC license, GPL-3.0-compatible); the rest is the standard library.
- **APIs:** establishes the public WebSocket endpoint (`/ws`) and protocol version 1 — the contract all future clients and changes depend on. A later breaking change to this envelope is a breaking change of the project (AGENTS.md §4).
- **Systems:** none; the server stays a single static binary with in-memory state.
