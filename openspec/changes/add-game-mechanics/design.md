# Design

## Context

See `proposal.md` — Why. The server today accepts connections on `/ws`, speaks the v1 envelope and answers every message except malformed ones with `unknown_type` (`internal/server/server.go`, `handleMessage`). Rooms, seats, the host and player names come from #5 (rooms and lobby), which has its own proposal; this change plays a game inside one of those rooms. Constraints (AGENTS.md §0): server-authoritative state, a player never learns their own identity before the game reveals it, in-memory state only, and new features must not need changes to unrelated features. Tests never bind well-known ports (AGENTS.md §7).

The owner's answers on issue #4 (comment of 2026-12-12) and on a call (2026-12-12):
- Each player is randomly assigned another player, and picks the identity for that player.
- A guess is right when most of the other players say yes. On a call (2026-12-13): "most" counts only the players who voted, and a tie counts as a wrong guess.
- The game ends once every player has guessed their own identity right.
- The minimum number of players is two, and the minimum number of games is one.
- New messages are added to protocol v1 without breaking it.
- Reconnecting a player is a separate new issue, out of scope here.

The owner's disconnect rules (issue #5 comment of 2026-12-12, restated in the project chat on 2026-12-14):
- A player who disconnects during gameplay is skipped and the game continues. The first draft of this design ended the game on any disconnect instead; the owner chose to revise it to the skip rule (Decision 8).
- When the disconnecting player is the host, the room makes the longest-seated player host (the rooms change, #5, owns that rule). The game does not care who the host is after `start_game`, so a mid-game host change does not touch it.
- A player who disconnects in the lobby, before a game starts, is removed from the room. That rule belongs to the rooms change (#5); here it means a room normally holds no disconnected members when `start_game` arrives, and the "players are the connected members" rule (Decision 2) covers the window where it still can (members who dropped mid-game while the previous game was ending).

## Goals / Non-Goals

**Goals**
- Eight simulated clients can play the mockup's flow (#8) over `/ws`: start, pick identities, ask, vote, guess, change turns, until the game ends.
- Each player's history (questions with tallies, guesses with results) can be rebuilt from `question_asked`, `votes`, `guess_made` and `guess_result`.
- Game rules live in one package that has no I/O and no knowledge of WebSockets, so they are tested directly.

**Non-Goals**
- Rooms, joining, leaving, the host role and seat order: #5.
- Reconnecting (`rejoin`, `game_state`, seat tokens): a new issue. The issue #4 text listed these; they move out with the owner's answer.
- Timers, skipping a slow voter, kicking players, scoring, rule variants.
- Bundled identity lists: players type identities.

## Decisions

1. **`internal/game` holds the rules as a pure state machine.** A `Game` takes intents (`Start`, `Pick`, `Ask`, `Vote`, `Guess`, `Disconnect`) with a player id and returns either an error code or a list of outgoing messages, each addressed to everyone or to one player. It never touches a connection. The server layer looks up the sender's room, calls the game under the room's lock and delivers the returned messages. Why: every rule, including "never send a player their own identity", is checked in fast table tests without sockets; adding a rule variant later means a new game type, not changes to rooms or the server (AGENTS.md §0).

2. **Phases: `picking` → `playing` → `ended`.** `start_game` creates a game in `picking`; the last `pick_identity` moves it to `playing` and sends `game_started`; a right guess that leaves every connected player having guessed right, or a disconnect that leaves fewer than two connected players, moves it to `ended`. One running game per room; a new `start_game` after `ended` replaces the old game. The game's players are the room members connected when `start_game` arrives; a member disconnected at start, or one who joins the room mid-game, is not in the game and plays from the next one (the server neither sends them the game's messages nor accepts game messages from them: they get `no_game`).

3. **Identity assignment is a random single cycle over the seats.** Shuffle the players, then each picks for the next one in the shuffled order, wrapping around. This guarantees nobody picks for themselves and everyone is picked for exactly once, for any count from two up. The game takes a random source as a parameter so tests can fix the seed. The picker of course knows the identity they picked; that matches the party game, where everyone but you sees your card.

4. **A turn is one action.** The issue doesn't say whether a "yes" lets a player keep asking. One question or one guess per turn keeps turns predictable and matches the mockup's turn indicator; a "keep asking on yes" variant can be added later as a rule option without changing the messages.

5. **Voting waits for every eligible voter.** Eligible voters are every *connected* player in the game except the asker or guesser, including players who already guessed right. When a voter disconnects while a vote is open, they stop being eligible and the vote resolves as soon as everyone still eligible has voted (their already-cast vote keeps counting). No timeout: Decision 8 removes the only way a vote can hang. `votes` and `guess_result` go out once, when the last needed vote arrives or the last missing voter disconnects.

6. **A guess is right on a strict majority of the votes cast.** More than half of the players who voted must say `yes`; a tie is wrong. Counting only votes cast (the owner's answer) keeps the rule correct if a later change lets players abstain or skips a slow voter; today every eligible player votes (Decision 5), so it is also more than half of the other players.

7. **One `vote` message for questions and guesses.** It carries exactly one of `question_id` or `guess_id`. Guesses accept only `yes` and `no`, since the owner described guess judging as yes or no. Ids are opaque short strings unique within a game (a counter is enough).

8. **A disconnected player is skipped, not fatal** (the owner's rule on #5). A player who disconnects mid-game keeps their game seat, marked disconnected, and the game goes on without them:
   - **Turns:** their turn is skipped every time it comes around, like a player who already guessed right. If it was their turn and no vote is open, the turn passes at once with a new `turn` message. A question or guess they left open resolves normally; messages addressed to a disconnected player are dropped.
   - **Votes:** they stop being eligible voters (Decision 5).
   - **Picking:** a pick *for* a disconnected player is dropped (they cannot play it), and the player they were to pick for is reassigned to the player who was picking for the disconnected one, with a new `pick_for`, unless that pick is already in. This keeps the single-cycle property among connected players; the disconnected player finishes the game with no identity, which the reconnect change will revisit.
   - **End:** the game ends once every connected player has guessed right (a disconnected player can never guess, with no reconnect yet). When a disconnect leaves fewer than two connected players, the game ends at once with `game_ended` (`reason: "player_left"`, naming the player), since no votes can be judged. The room itself survives (#5), so the host can start again; until reconnect lands, a disconnected player cannot return within the same game.
   - **Host:** if the disconnected player was the host, the room hands the host role to the longest-seated connected member (#5's rule). The running game is unaffected: the host only matters to `start_game`.

9. **Who receives what.** `pick_for` and the extra `identity` field on a right `guess_result` go to one player. `game_started` is built per player, leaving out that player's own identity. Everything else goes to every connected player in the game — not to room members outside the game (Decision 2). A test helper scans every message a client receives for its own identity until its right guess (spec: "Nothing leaks during play").

10. **Error codes.** New codes in `internal/protocol`: `not_host`, `too_few_players`, `game_in_progress`, `not_your_turn`, `bad_vote`, `no_game`. Payload problems (missing or overlong `text`, `name`, `identity`) reuse `bad_message`. Every error leaves the game unchanged and the connection open, like today's errors.

11. **Limits.** Identity and guess at most 100 characters, question at most 200, counted in Unicode code points after trimming spaces. Well under the 64 KiB message limit; they keep tallies and histories small.

## Protocol impact

All new messages use the v1 envelope (`v` = 1) and are new `type` values, so the change is additive. An existing client that only knows `hello` and `error` sees no difference: it never sends game messages, and the server never sends it game messages unless it is a player in a running game. The protocol version stays 1 and nothing in `message-protocol` changes. The message names follow the issue's proposal, plus `pick_for`, `pick_identity`, `guess_made` and `game_ended`, which the flow needs and the issue didn't list.

| Direction | Type | Data |
|---|---|---|
| client → server | `start_game` | `{}` |
| client → server | `pick_identity` | `{"identity"}` |
| client → server | `ask` | `{"text"}` |
| client → server | `vote` | `{"question_id" or "guess_id", "vote"}` |
| client → server | `guess` | `{"name"}` |
| server → one | `pick_for` | `{"player_id"}` |
| server → each | `game_started` | `{"players", "others": [{"player_id", "name", "identity"}], "turn"}` |
| server → all | `question_asked` | `{"question_id", "asker", "text"}` |
| server → all | `votes` | `{"question_id", "asker", "tally": {"yes", "no", "not_sure"}}` |
| server → all | `guess_made` | `{"guess_id", "player_id", "guess"}` |
| server → all | `guess_result` | `{"player_id", "guess", "correct", "tally": {"yes", "no"}}`, plus `identity` for the guesser when right |
| server → all | `turn` | `{"player_id"}` |
| server → all | `game_ended` | `{"reason": "all_guessed" \| "player_left", "player_id"?}` |

## Risks / Trade-offs

- [#5's room model may name things differently (player id, seat order, host)] → this change consumes rooms through a small interface (players in seat order, host, send to one, send to all) and follows #5's names when #5 lands first. Implementation starts after #5's change is merged.
- [A game can limp along with few connected players, and a disconnected player never finishes] → the owner's skip rule; the two-connected-players floor ends the degenerate case, and the reconnect issue gives dropped players a way back.
- [The picking reassignment (Decision 8) adds the trickiest state transitions of the change] → confined to the `picking` phase in `internal/game` and covered by seeded table tests over every disconnect-order permutation for small player counts.
- [A player can stall the game by never voting] → accepted for a party game among friends; a vote timeout can be added later without changing the messages.
- [Majority judging lets players wave a wrong guess through] → that is the owner's rule; the server only counts votes.

## Migration Plan

Additive; nothing to migrate. Rollback is reverting the merge commit. Clients that don't use games are unaffected.

## Open Questions

1. **"The minimum number of games is one."** This design reads it as: a room plays at least one game, and the host can start another after it ends. If it means something else (for example a set number of games per session), the start rules change.
