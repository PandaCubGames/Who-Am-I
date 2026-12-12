# Design

## Context

See `proposal.md` — Why. The repository currently has only the `cmd/whoami-server` stub and no packages. Constraints that shape this design (AGENTS.md §0): single static binary (`CGO_ENABLED=0`), no external services, in-memory state, clients of any kind connect over WebSocket, and the message protocol is versioned from day one. Tests must not bind well-known ports (AGENTS.md §7).

## Goals / Non-Goals

**Goals**
- A running server a WebSocket client can connect to, with the envelope all later changes reuse.
- Package boundaries that let rooms/game logic arrive later without touching this foundation.

**Non-Goals**
- No rooms, players, identities or turns.
- No TLS termination (operators put a reverse proxy in front; the server speaks plain HTTP/WS).
- No client code of any kind.
- No authentication; there is nothing to protect yet. Revisit when rooms exist.

## Decisions

1. **WebSocket library: `github.com/coder/websocket`** (ISC, GPL-3.0-compatible).
   - Why: minimal, context-aware API; actively maintained; pure Go (keeps `CGO_ENABLED=0` builds trivial); built-in read-limit support.
   - Alternatives: `gorilla/websocket` (BSD-2) — fine license but callback/pump-style API with more boilerplate for ping handling; `golang.org/x/net/websocket` — effectively frozen, lacks modern features.

2. **Package layout**
   - `cmd/whoami-server` — flag parsing, signal handling, wiring; no logic worth testing beyond flags.
   - `internal/protocol` — envelope type (`v`, `type`, `data`), protocol version constant, encode/decode, error codes (`bad_message`, `unsupported_protocol`, `unknown_type`). Pure data, no I/O, trivially testable.
   - `internal/server` — HTTP server, `/ws` accept, `/healthz`, connection registry, keepalive, graceful shutdown.
   - Why `internal/`: nothing here is a public Go API; the public contract is the wire protocol.

3. **Configuration: one `-addr` flag, default `:8080`.** No config file, no env vars yet; later changes add flags as features need them. Simplest thing that satisfies the spec.

4. **Server version string: `var Version = "dev"` in `internal/server`,** overridable at release time with `-ldflags -X`. Reading the `VERSION` file at runtime would break single-file distribution, and embedding it ties builds to the repo layout; a linker variable is the standard Go answer.

5. **Keepalive: server pings every 20s with a 10s pong deadline,** constants in `internal/server`. Values chosen to detect dead clients within ~30s without chatter; they are implementation details (not spec'd) so they can be tuned freely.

6. **Message size limit: 64 KiB read limit per message.** Who-Am-I payloads are tiny; the limit exists to bound memory per connection. `coder/websocket`'s `SetReadLimit` closes the connection with status 1009 (message too big) when exceeded, and the spec documents exactly that code so clients see one wire behavior.

7. **Graceful shutdown via `signal.NotifyContext` + `http.Server.Shutdown`** with a 5s timeout; the connection registry closes each live WebSocket with close status 1001 (going away). `main` passes a context down so tests can drive shutdown without sending real signals. The registry and a shutting-down flag share one lock, set atomically with the close pass: once shutdown starts, new upgrades are refused with HTTP 503 and a connection that slipped past the handler's check is turned away at registration with 1001, because `http.Server.Shutdown` never touches hijacked connections and would otherwise let it escape the close.

8. **Accept any origin** (`InsecureSkipVerify` equivalent: `OriginPatterns: ["*"]`). The spec requires it: clients are not web pages served by this server, and there are no credentials or cookies to protect, so CSWSH does not apply yet. Recorded here so the decision is revisited deliberately if authentication arrives.

## Risks / Trade-offs

- [Any-origin accept becomes unsafe if cookie-based auth is ever added] → the decision is recorded here and in the spec; an auth change must revisit `websocket-connection`.
- [Fixed keepalive/limit constants may not suit all deployments] → they are unexported constants now; promoting them to flags later is a backward-compatible change.
- [`coder/websocket` was renamed from `nhooyr.io/websocket` once] → pinned in `go.mod`/`go.sum`; a future rename is a `chore` branch.

## Migration Plan

First real server code; nothing to migrate. Rollback is reverting the merge commit — the protocol gains users only once clients exist.

## Open Questions

None.
