# Tasks

Per AGENTS.md §5: one task, one commit, hooks passing, each commit stands on its own. Per AGENTS.md §7: every task adds the tests named in it, in the same commit; no existing test is changed, skipped or deleted. Implementation starts after the owner approves this proposal.

## 1. Protocol

- [x] 1.1 Add the room message types and payload structs to `internal/protocol/messages.go` (client: `create_room`, `join_room`, `find_rooms`; server: `room_joined`, `room_update`, `rooms`) and the new error codes (`room_not_found`, `bad_password`, `name_taken`, `already_in_room`) to `protocol.go`. New tests in a new `internal/protocol/room_messages_test.go`: each server message encodes to the v1 envelope with the documented fields; each client payload decodes; empty, missing and overlong fields (name 50, player name 30, password 100 code points, trimmed) are rejected with `bad_message`; no encoded message carries a password field.

## 2. Rooms (`internal/room`)

- [x] 2.1 Add `internal/room` with `Registry` and `Room`: create with code generation (4 uppercase letters, no `I`/`O`, injected random source, unique among live rooms, redraw on collision), find by exact code or name substring (case-insensitive, newest first, at most 50, member counts, `has_password`), join with password and player-name checks, seat order = join order, creator = host. Tests: creation seats the creator as host; codes unique over many rooms and a forced collision redraws; find by name, by code and list-all; join errors `room_not_found`, `bad_password`, `name_taken` change nothing; two rooms stay independent.
- [x] 2.2 Add leaving, host handover and expiry to `internal/room` (reworked to the owner's rule of 2026-12-14): a member who disconnects in the lobby is removed and their name freed, the longest-seated remaining member becomes host when the host leaves (a memberless room's next joiner becomes host), a room is empty while it has no members, an injected clock stamps emptiness and a sweep removes rooms empty for two hours, a join clears the stamp. Tests: a leave shrinks the roster and frees the name; host handover to the second seat; a join to a memberless room makes the joiner host; expiry exactly at two hours with a moved clock; a join just before expiry keeps the room.

## 3. Server wiring

- [x] 3.1 Route room messages in `internal/server`: `create_room`, `join_room`, `find_rooms` from a connection to the registry, one room per connection (`already_in_room`), `room_joined` to the actor, `room_update` to the other members, remove the member when a connection closes (the owner's rule of 2026-12-14). Tests through `net/http/httptest`: create then join across two clients and both see the same roster; `find_rooms` answers only the asker; a disconnect sends the survivors `room_update` without the dropped member; a client that only knows `hello` and `error` still gets `hello` first and `unknown_type` for unknown types.
- [ ] 3.2 Add the end-to-end lobby test from the issue's acceptance: over `httptest`, a client creates a password-protected room, a second finds it by name and by code, fails to join with a wrong password, joins with the right one, both see the roster update in seat order with the host marked, and a third client's `join_room` with a taken name fails while the roster stays intact.
- [x] 3.3 Rework the lobby disconnect to the owner's rule of 2026-12-14 across `internal/room` and `internal/server`: a member who disconnects in the lobby is removed (seat gone, name free), host passes to the longest-seated remaining member, a memberless room expires after two hours and its next joiner becomes host. The branch's own tests from 2.2 and 3.1 are updated to the new rule (none of them is on `main`).

## 4. Documentation

- [ ] 4.1 Update `CHANGELOG.md` (Unreleased, Added) with the room messages and rules, and mention rooms in `README.md` where the protocol is described. Verify the docs match the spec; hooks pass.

## Workflow follow-up

- Issue #5 already exists; the implementing PR body says `Closes #5`.
- The gameplay change (`add-game-mechanics`, #4, branch `feat/4`) starts after this change is merged.
- Archive the change with `/opsx:archive` after the owner merges the implementing PR.
