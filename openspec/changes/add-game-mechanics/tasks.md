# Tasks

Per AGENTS.md §5: one task, one commit, hooks passing, each commit stands on its own. Per AGENTS.md §7: every task adds the tests named in it, in the same commit; no existing test is changed, skipped or deleted. Implementation starts after the owner approves this proposal and after #5's rooms change is merged.

## 1. Protocol

- [x] 1.1 Add the game message types and payload structs to `internal/protocol/messages.go` (client: `start_game`, `pick_identity`, `ask`, `vote`, `guess`; server: `pick_for`, `game_started`, `question_asked`, `votes`, `guess_made`, `guess_result`, `turn`, `game_ended`) and the new error codes (`not_host`, `too_few_players`, `game_in_progress`, `not_your_turn`, `bad_vote`, `no_game`) to `protocol.go`. New tests in a new `internal/protocol/game_messages_test.go`: each server message encodes to the v1 envelope with the documented fields; each client payload decodes, and missing or overlong fields are rejected with `bad_message`; `vote` with both or neither of `question_id`/`guess_id` is rejected.

## 2. Game rules (`internal/game`)

- [x] 2.1 Add `internal/game` with the `Game` state machine, its phases and `Start`: host-only, at least two connected players, only connected members become players, one running game per room, a new game allowed after `ended`. Tests: `not_host`, `too_few_players` (counting connected members only), `game_in_progress`, restart after end, a disconnected member is not in the game.
- [x] 2.2 Add identity assignment and `Pick`: a random single cycle with an injected random source, one `pick_for` per player, replaceable picks, length checks, `game_started` per player once every needed pick is in. Tests: for 2 to 8 players over many seeds, nobody picks for themselves and everyone is picked for exactly once; two players pick for each other; each `game_started` leaves out its recipient's own identity.
- [x] 2.3 Add turns, `Ask` and question voting: seat order, one action per turn, `not_your_turn`, `bad_vote` for the asker, double votes and closed questions, tally and `turn` once every needed vote is in, skipping players who guessed right. Tests for each rule, including the four-player tally scenario from the spec.
- [x] 2.4 Add `Guess` and guess judging: `guess_made`, yes or no votes only, more than half of the votes cast for a right guess with a tie counting as wrong, `identity` only on the guesser's right `guess_result`, players who guessed right keep voting and take no more turns. Tests: right and wrong guesses, a tie judged wrong, `not_sure` rejected, identity sent to the guesser only.
- [x] 2.5 Add `Disconnect` and the end of the game: a disconnected player keeps their seat and is skipped (turns, voter eligibility, open votes resolve without them, the current player's disconnect passes the turn), the picking reassignment from the spec, `game_ended` with `all_guessed` once every connected player has guessed right, `player_left` when fewer than two connected players remain, `no_game` for game messages afterwards. Tests: the spec's disconnect scenarios (skipped turns, the last missing voter disconnecting, a picker disconnecting before picking over seeded permutations, a disconnected player not holding the game open), both endings, messages after the end.

## 3. Server wiring

- [x] 3.1 Route game messages in `internal/server` from a connection to its room's game (rooms from #5), deliver the returned messages to one player or the whole room, reply `no_game` outside a game, and call `Leave` when a connection closes. Tests through `net/http/httptest`: `ask` without a game gets `no_game` and stays connected; a client that only knows `hello` and `error` still gets `hello` first and `unknown_type` for unknown types; a disconnect mid-game sends `player_left` to the others.
- [x] 3.2 Add the end-to-end test from the issue's "done when": eight simulated clients over `httptest` play start, pick, ask, vote, guess and change turns until `game_ended`, each client rebuilds every player's history from the messages, and a helper checks that no client receives its own identity before its right guess.

## 4. Documentation

- [x] 4.1 Update `CHANGELOG.md` (Unreleased, Added) with the gameplay messages and rules, and mention the game flow in `README.md` where the protocol is described. Verify the docs match the spec; hooks pass.

## Workflow follow-up

- Issue #4 already exists; the implementing PR body says `Closes #4`.
- Open the new issue for reconnecting a player (`rejoin`, `game_state`, keeping the seat) on the owner's approval.
- Archive the change with `/opsx:archive` after the owner merges the implementing PR.
