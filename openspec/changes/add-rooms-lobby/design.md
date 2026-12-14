# Design

## Context

See `proposal.md` — Why. The server today accepts connections on `/ws`, speaks the v1 envelope and answers every message except malformed ones with `unknown_type` (`internal/server/server.go`, `handleMessage`). Constraints (AGENTS.md §0): server-authoritative state, in-memory only, new features must not need changes to unrelated features, and tests never bind well-known ports (§7).

The owner's answers on issue #5 (comment of 2026-12-12):
- There is no maximum number of players per room.
- A player who disconnects stays in the room and shows to everyone as disconnected.
- An empty room is removed after two hours.

From the issue body and the mockup (#8): rooms are found by code or name, joined by a 4-letter code, a room can have an optional password, and the host starts the game. The gameplay change (`add-game-mechanics`, #4) consumes rooms through a small surface: members in seat order, player ids and names, the host, send to one member, send to all.

## Goals / Non-Goals

**Goals**
- Two simulated clients can create and join a room over `/ws` and both see the same roster, in seat order, with the host marked — the lobby the mockup (#8) draws.
- Rooms are found by exact code or by part of the name; many rooms run at once without touching each other.
- Room rules live in one package with no I/O, tested directly without sockets.

**Non-Goals**
- The game (#4): starting it, identities, turns. This change only has to hand the gameplay change its room surface.
- Reconnecting to a seat: its own issue. Here a disconnected member is roster state, nothing more.
- Leaving a room on purpose, kicking, room settings after creation, persistence, limits on the number of rooms.

## Decisions

1. **`internal/room` holds rooms as plain state, no I/O.** A `Registry` creates, finds and expires rooms under one lock; a `Room` holds members in seat order, the host, the code, name and password. Operations take a player id and return either an error code or the new roster, and the server layer delivers messages — the same split as the gameplay change's `internal/game`, so the two packages meet in the server without knowing each other.

2. **Room codes are 4 uppercase letters, server-generated and unique among live rooms.** The alphabet drops easily confused letters (`I`, `O`). The registry takes a random source as a parameter so tests fix the seed; on a collision it draws again. 24⁴ ≈ 332k codes is plenty for a party server; creation fails only if the space is exhausted, which tests cover with a tiny injected alphabet.

3. **Names and limits.** Room name 1–50 characters, player name 1–30, password 1–100 — counted in Unicode code points after trimming spaces, like the gameplay change's limits. Room names may collide (the code is the identity); player names are unique within their room (`name_taken`), because the mockup shows players by name. Payload problems reuse `bad_message`.

4. **One `room_update` broadcast carries the whole lobby.** Every roster change (join, disconnect, host change) sends every member the full room state: `{code, name, host, players: [{player_id, name, connected}]}` in seat order. The joiner gets `room_joined`, the same fields plus their own `player_id`. Why: the lobby is small, a full snapshot cannot drift, and the client needs no delta logic — it redraws the list. Per-event messages (`player_joined`, `player_left`) can be added later if a client wants animation.

5. **Finding rooms is one request, one reply.** `find_rooms` (`{"query"?}`) answers only the asker with `rooms`: up to 50 rooms, newest first, each `{code, name, players, has_password}` where `players` counts members. A query matching a code (case-insensitive, exact) or part of a name (case-insensitive) filters the list; no or empty query lists all. The password itself never appears in any list or roster.

6. **Join by code only.** "Search for a room by its code or name and join it" (#5) splits into: find resolves names to codes, join takes the code (#8 joins by code). One join path keeps the errors simple; joining by an ambiguous name would need its own conflict answer.

7. **The creator is the host; the host is always connected when possible.** When the host disconnects, the longest-seated connected member becomes host, announced by the next `room_update`; if nobody is connected the room keeps the old host and is empty (Decision 9). When the old host's seat is gone (never, until leaving lands) nothing else moves. Why: #8 says the host starts the game, so a room whose host dropped must not be stuck. The owner has not ruled on handover; flagged in Open Questions.

8. **A disconnected member keeps the seat, marked `connected: false`** (the owner's answer). They stop receiving messages (their connection is gone) and, until the reconnect issue lands, cannot return — their name stays taken and their seat stays in order. The gameplay change decides for itself what a mid-game disconnect does (today: ends the game); rooms only record the flag and tell the room.

9. **A room with no connected members is empty; empty rooms are removed after two hours.** The registry stamps the room when its last connected member drops and a sweep removes it two hours later; any reconnect-era return clears the stamp. The clock is injected so tests move time instead of sleeping. Two hours is the owner's number.

10. **One room per connection.** `create_room` and `join_room` from a connection that is already in a room get `already_in_room`; `find_rooms` works any time. A connection's room is the server's map from connection to member, taken under the registry lock.

11. **Error codes.** New codes in `internal/protocol`: `room_not_found`, `bad_password`, `name_taken`, `already_in_room`. Every error leaves rooms unchanged and the connection open, like today's errors. A wrong password and an unknown code are distinct codes because the mockup can say which field to fix; the password is a party-game gate, not a secret worth hiding the difference for.

## Protocol impact

All new messages use the v1 envelope (`v` = 1) and are new `type` values, so the change is additive. An existing client that only knows `hello` and `error` sees no difference. The protocol version stays 1 and nothing in `message-protocol` changes.

| Direction | Type | Data |
|---|---|---|
| client → server | `create_room` | `{"name", "player_name", "password"?}` |
| client → server | `join_room` | `{"code", "player_name", "password"?}` |
| client → server | `find_rooms` | `{"query"?}` |
| server → one | `rooms` | `{"rooms": [{"code", "name", "players", "has_password"}]}` |
| server → one | `room_joined` | `{"player_id", "code", "name", "host", "players": [{"player_id", "name", "connected"}]}` |
| server → all | `room_update` | `{"code", "name", "host", "players": [{"player_id", "name", "connected"}]}` |

## Risks / Trade-offs

- [A disconnected member blocks their name and seat forever, with no rejoin yet] → accepted: it is the owner's lobby rule, the empty-room sweep reclaims abandoned rooms, and the reconnect issue gives the seat a way back.
- [No cap on rooms or members: one client can create rooms in a loop] → accepted for a party server among friends; the two-hour sweep bounds the damage, and a cap is a one-line follow-up if it is ever abused.
- [Full-roster broadcasts grow with room size] → rooms are party-sized; with no player cap a huge room means big messages, still far under the 64 KiB limit for hundreds of members.
- [Host handover is my rule, not the owner's] → flagged below; changing it later only changes who `room_update` names as host.

## Migration Plan

Additive; nothing to migrate. Rollback is reverting the merge commit. Clients that ignore rooms are unaffected.

## Open Questions

1. **Host handover** (Decision 7): when the host disconnects, the longest-seated connected member becomes host. Fine, or should the room wait for the host?
2. **Room name search** (Decision 5): substring match, newest first, capped at 50 — good enough for the lobby screen?
