# Tasks

Per AGENTS.md §5: one task, one commit, hooks passing, each commit stands on its own.

## 1. Protocol package

- [x] 1.1 Create `internal/protocol` with the envelope type (`v`, `type`, `data` JSON fields), the `ProtocolVersion = 1` constant, `Encode`/`Decode` functions, and the error codes `bad_message`, `unsupported_protocol`, `unknown_type` as typed constants. Decode rejects non-JSON input, a missing/empty `type`, and `v != 1`, each with its matching code. Verify with new table-driven tests in `internal/protocol/protocol_test.go` covering round-trip encode/decode and each rejection case; `go test ./internal/protocol` passes.
- [x] 1.2 Add the `hello` and `error` message types to `internal/protocol`: constructors `NewHello(serverVersion string)` (data: `protocol`, `server`) and `NewError(code, message string)` (data: `code`, `message`). Verify with new tests asserting the exact JSON field names and values; `go test ./internal/protocol` passes.

## 2. Server package

- [x] 2.1 Add `github.com/coder/websocket` (check: ISC license, GPL-3.0-compatible) and create `internal/server` with `New(addr string)` returning a server whose handler serves `GET /healthz` → 200 and rejects non-upgrade requests to `/ws` with a 4xx. Verify with new `httptest`-based tests in `internal/server/server_test.go` for both routes; `go test ./internal/server` passes.
- [x] 2.2 Implement the `/ws` upgrade (any origin) in `internal/server`: on connect, send `hello` with `data.protocol = 1` and `data.server` from `var Version = "dev"`; apply a 64 KiB read limit. Verify with a new test that dials the `httptest` server over WebSocket and asserts the first message is the exact `hello` envelope; `go test ./internal/server` passes.
- [x] 2.3 Implement the read loop: decode each client message with `internal/protocol`; reply `error(bad_message)` to invalid JSON/envelope, `error(unsupported_protocol)` to `v != 1`, `error(unknown_type)` to any valid envelope (no types exist yet), keeping the connection open after each. Verify with new tests driving each case over a real WebSocket dial and asserting the connection still answers afterwards; `go test ./internal/server` passes.
- [x] 2.4 Implement keepalive: ping every 20s, close connections that miss the 10s pong deadline; make the intervals unexported fields so tests can shorten them. Verify with a new test using short intervals showing an unresponsive client is closed and a responsive one stays; `go test ./internal/server` passes.
- [ ] 2.5 Implement `Run(ctx)` with graceful shutdown: on context cancel, stop accepting, close each live WebSocket with close status 1001 (going away), shut the HTTP server down within 5s, and return nil; a bind failure returns an error naming the address. Verify with new tests: cancel with an open connection asserts the client sees status 1001; `Run` on an occupied address (grab a `127.0.0.1:0` listener first) returns an error; `go test ./internal/server` passes.

## 3. Entry point and docs

- [ ] 3.1 Rewrite `cmd/whoami-server/main.go`: parse `-addr` (default `:8080`), wire `signal.NotifyContext` (SIGINT, SIGTERM) into `server.Run`, exit non-zero with the error on failure. Verify by running `go run ./cmd/whoami-server -addr 127.0.0.1:0` manually: it starts, `/healthz` answers, Ctrl-C exits cleanly with status 0; `go vet ./...` and `go test ./...` pass.
- [ ] 3.2 Update `CHANGELOG.md` (Unreleased → Added: WebSocket foundation, protocol v1) and `README.md` (replace "no playable server yet" status with: the server runs, speaks protocol v1 on `/ws`, has no game logic yet; document `-addr`). Verify the claims match `AGENTS.md` §0 and the implemented behavior; hooks pass on commit.

## Workflow follow-up

- Open the GitHub issue for this change on the owner's approval (AGENTS.md); the implementing PR body says `Closes #<n>`.
- Before asking to merge: `test -z "$(gofmt -l .)"`, `go vet ./...`, `go test ./...` (AGENTS.md §7).
- Archive the change with `/opsx:archive` after the owner merges the PR.
