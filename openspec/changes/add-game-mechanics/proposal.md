# Proposal

> Answers #4. The issue already exists, so no new one is opened (AGENTS.md, "Work on an issue starts with a proposal"). Depends on #5 (rooms and lobby), which has its own proposal.

## Why

The server has a WebSocket foundation and protocol v1, but nothing to play: no game starts, no identities are handed out, nobody can ask a question or guess. Issue #4 asks for the gameplay endpoints the web client mockup (#8) needs, so a room full of players can play a full game of "Who Am I?" over `/ws`.

## What Changes

- Add a game that the host of a room starts with `start_game`. A game needs at least two connected players; members who are disconnected when it starts, and members who join the room while it runs, are not in it and play from the next game. A room plays at least one game, and when a game ends the host can start another in the same room.
- Add identity picking: when the game starts, the server gives each player a different player to pick an identity for, at random, and never the player themselves. Each player sends the identity they picked. The game moves on once every identity is in.
- Add turns: players take turns in seat order. On your turn you either ask a yes or no question about your identity, or guess it.
- Add voting on questions: every other player answers `yes`, `no` or `not_sure`. Once all of them have voted, the server sends everyone the tally and the turn moves on.
- Add guessing: when a player guesses, every other player answers `yes` or `no`. The guess is right when more than half of the players who voted say yes; a tie counts as a wrong guess. A right guess reveals the player's identity to them and they sit out the rest of the game; a wrong guess passes the turn.
- Add the end of the game: it ends once every connected player has guessed their identity right.
- Add the disconnect rule (the owner's answer on #5): a player who disconnects mid-game stays in the game but is skipped — the game skips their turn every time it comes around to them, and votes stop waiting for them. If a disconnect leaves fewer than two connected players, the game ends and the host can start a new one.
- Keep the core rule of the project: a player never receives their own identity before they guess it right.
- All new messages are added to protocol v1 without breaking it. Existing clients that only know `hello` and `error` keep working; the protocol version stays 1.
- **Out of scope:** rooms and the lobby (#5), and reconnecting a dropped player (`rejoin`, `game_state`), which moves to a new issue of its own. Until that issue lands, a disconnected player cannot return; the game skips them for the rest of that game.

## Capabilities

### New Capabilities
- `gameplay`: starting a game in a room, picking identities, turn order, asking and voting on questions, guessing and judging guesses, the end of the game, and the game's messages and errors on protocol v1.

### Modified Capabilities

_None._ The `message-protocol` envelope, `hello` and `error` stay exactly as specified; this change only adds new message types and error codes inside v1.

## Impact

- **Code:** a new `internal/game` package (pure game state and rules, no I/O), new message types and error codes in `internal/protocol`, and routing in `internal/server` from a connection's room to its game. It builds on the room and player model from #5.
- **APIs:** adds client messages `start_game`, `pick_identity`, `ask`, `vote`, `guess` and server messages `pick_for`, `game_started`, `question_asked`, `votes`, `guess_made`, `guess_result`, `turn`, `game_ended` to protocol v1. Additive only: a backward-compatible MINOR change once the project is past 0.x (AGENTS.md §4).
- **Dependencies:** none new.
- **Systems:** none; game state stays in memory in the single binary.
