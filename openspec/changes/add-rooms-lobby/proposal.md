# Proposal

> Answers #5. The issue already exists, so no new one is opened (AGENTS.md, "Work on an issue starts with a proposal"). The gameplay change (#4, `add-game-mechanics`) depends on this one and starts after it is merged.

## Why

The server speaks protocol v1 but every connection is alone: there is nowhere to meet. Issue #5 asks for rooms — create one, find it by code or name, join it (optionally behind a password), and wait in a lobby until the host starts the game — and the web client mockup (#8) builds its first two screens on exactly that. The gameplay change (#4) needs the room model (members in seat order, a host, send to one or all) before it can be wired in.

## What Changes

- Add rooms: a player creates a room with a room name, their player name and an optional password, and gets back a server-generated, unique 4-letter room code (#8's "join with a 4-letter code").
- Add finding rooms: a client asks for rooms by code or by part of the name and gets a list (code, name, member count, whether a password is needed). Codes are unique; room names may collide.
- Add joining: a player joins by room code with their player name, giving the password when the room has one. Wrong password, unknown code, a player name already taken in that room, or create/join from a connection already in a room are errors that change nothing.
- Add the lobby roster: everyone in the room sees the members in seat order (join order) and who the host is; every change is broadcast. Each member carries a `connected` flag for the game change's mid-game disconnects; in the lobby it is always true.
- The creator is the host. When the host leaves the lobby, the longest-seated remaining member becomes host, so the game can still be started (#8: "The host starts the game").
- A member who disconnects in the lobby is removed from the room (the owner's rule of 2026-12-14, replacing the earlier keep-the-seat answer on #5): the game has not started, so nothing is lost, and their name is free again. Mid-game disconnects are the gameplay change's business (#4): there the player keeps the seat and is skipped.
- Rooms have no maximum number of players (the owner's answer on #5). A room with no members is empty; an empty room is removed after two hours (the owner's answer on #5).
- The password is an invite gate for a party game, not a security boundary: it travels inside WebSocket messages and is never logged, but the server does not defend it against a determined attacker.
- All new messages are added to protocol v1 without breaking it; `hello`, `error` and the treatment of existing clients stay exactly as specified.
- **Out of scope:** the game itself (#4), reconnecting to a seat (`rejoin`, its own issue), kicking members, leaving a room on purpose, timers, and any persistence — rooms live in memory and die with the server.

## Capabilities

### New Capabilities
- `rooms`: creating a room, codes and names, finding rooms, joining with an optional password, the lobby roster in seat order, the host role and host handover, disconnected members, empty-room expiry, and the room messages and errors on protocol v1.

### Modified Capabilities

_None._ The `message-protocol` envelope, `hello` and `error` stay exactly as specified; this change only adds new message types and error codes inside v1.

## Impact

- **Code:** a new `internal/room` package (room registry and room state, no I/O), new message types and error codes in `internal/protocol`, and routing in `internal/server` from a connection to the room it is in.
- **APIs:** adds client messages `create_room`, `join_room`, `find_rooms` and server messages `room_joined`, `room_update`, `rooms` to protocol v1, plus error codes `room_not_found`, `bad_password`, `name_taken`, `already_in_room`. Additive only.
- **Dependencies:** none new.
- **Systems:** none; room state stays in memory in the single binary.
