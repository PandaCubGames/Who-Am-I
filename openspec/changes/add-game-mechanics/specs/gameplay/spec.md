## ADDED Requirements

### Requirement: Host starts a game
The host of a room SHALL start a game with a `start_game` message (`data` = `{}`). The server SHALL accept it only from the room's host, only when the room has at least two players, and only when no game is running in that room. Otherwise it SHALL reply with an `error`: `not_host`, `too_few_players` or `game_in_progress`, and change nothing. When a game ends, the host MAY start a new one in the same room.

#### Scenario: Host starts with two players
- **WHEN** the host of a room with two players sends `start_game`
- **THEN** a game starts and identity picking begins for both players

#### Scenario: A player who is not the host tries to start
- **WHEN** a player who is not the host sends `start_game`
- **THEN** that player receives an `error` with code `not_host` and no game starts

#### Scenario: Host alone in the room
- **WHEN** the host of a room with one player sends `start_game`
- **THEN** the host receives an `error` with code `too_few_players`

#### Scenario: Game already running
- **WHEN** the host sends `start_game` while a game is running in the room
- **THEN** the host receives an `error` with code `game_in_progress` and the running game is unchanged

#### Scenario: A second game after the first ends
- **WHEN** a game has ended and the host sends `start_game` again
- **THEN** a new game starts in the same room

### Requirement: Each player picks another player's identity
When a game starts, the server SHALL give every player exactly one other player to pick an identity for, chosen at random so that no player picks their own and every player is picked for by exactly one other player. The server SHALL tell each player only their own assignment, with a `pick_for` message (`{"player_id"}`). Each player SHALL answer with `pick_identity` (`{"identity": "..."}`), a non-empty string of at most 100 characters; a second `pick_identity` from the same player before the game moves on SHALL replace the first. Once every player has picked, the game SHALL move on to turns.

#### Scenario: Nobody picks for themselves
- **WHEN** a game starts with any number of players from two up
- **THEN** each player receives one `pick_for` naming a different player, and every player is named in exactly one `pick_for`

#### Scenario: Two players pick for each other
- **WHEN** a game starts with exactly two players
- **THEN** each player's `pick_for` names the other player

#### Scenario: Empty identity
- **WHEN** a player sends `pick_identity` with an empty or overlong identity
- **THEN** that player receives an `error` with code `bad_message` and their pick is unchanged

#### Scenario: Last pick starts the turns
- **WHEN** the last player who has not picked sends a valid `pick_identity`
- **THEN** every player receives `game_started`

### Requirement: A player never learns their own identity early
The server SHALL NOT send a player their own identity, in any message, until that player has guessed it right. Each player's `game_started` (`{"players", "others": [{"player_id", "name", "identity"}], "turn"}`) SHALL list every other player's identity and SHALL leave out their own.

#### Scenario: game_started hides your own identity
- **WHEN** the game moves to turns
- **THEN** each player's `game_started` lists the identities of all other players and contains no entry, field or value carrying their own identity

#### Scenario: Nothing leaks during play
- **WHEN** four simulated clients play a whole game
- **THEN** no message any client receives before its own right guess contains that client's identity

### Requirement: Turns in seat order
Players SHALL take turns in seat order, starting with the first seat. A turn is one action: either one `ask` or one `guess`. When the action is resolved, the turn SHALL pass to the next player in seat order who has not yet guessed right, and the server SHALL send every player a `turn` message (`{"player_id"}`). A player who sends `ask` or `guess` when it is not their turn, or while votes are still open, SHALL receive an `error` with code `not_your_turn`.

#### Scenario: Turn passes after a question
- **WHEN** the votes on the current player's question are all in
- **THEN** every player receives `turn` naming the next player in seat order

#### Scenario: Asking out of turn
- **WHEN** a player whose turn it is not sends `ask`
- **THEN** that player receives an `error` with code `not_your_turn` and no question is asked

#### Scenario: Players who guessed right are skipped
- **WHEN** the turn passes and the next player in seat order has already guessed right
- **THEN** the turn goes to the next player after them who has not

### Requirement: Asking and voting on questions
On their turn a player SHALL ask a yes or no question about their identity with `ask` (`{"text": "..."}`), a non-empty string of at most 200 characters. The server SHALL send every player `question_asked` (`{"question_id", "asker", "text"}`). Every player except the asker SHALL answer with `vote` (`{"question_id", "vote": "yes" | "no" | "not_sure"}`). Once all of them have voted, the server SHALL send every player `votes` (`{"question_id", "asker", "tally": {"yes", "no", "not_sure"}}`) and pass the turn. A vote from the asker, a second vote from the same player, or a vote for a question that is not open SHALL get an `error` with code `bad_vote` and SHALL NOT change the tally.

#### Scenario: Everyone votes and sees the tally
- **WHEN** in a four-player game the asker sends `ask` and the three others vote `yes`, `yes` and `not_sure`
- **THEN** every player receives `votes` with tally `yes` = 2, `no` = 0, `not_sure` = 1

#### Scenario: The asker cannot vote
- **WHEN** the asker sends `vote` on their own question
- **THEN** the asker receives an `error` with code `bad_vote` and the tally is unchanged

#### Scenario: Double vote
- **WHEN** a player votes twice on the same question
- **THEN** the second vote gets an `error` with code `bad_vote` and only the first counts

### Requirement: Guessing and judging a guess
On their turn a player SHALL guess their identity with `guess` (`{"name": "..."}`), a non-empty string of at most 100 characters. The server SHALL send every player `guess_made` (`{"guess_id", "player_id", "guess"}`). Every player except the guesser SHALL answer with `vote` (`{"guess_id", "vote": "yes" | "no"}`); `not_sure` is not accepted on a guess. A `vote` SHALL carry exactly one of `question_id` or `guess_id`, otherwise it gets an `error` with code `bad_vote`. Once all of them have voted, the guess SHALL count as right when more than half of the players who voted said `yes`, and a tie SHALL count as wrong, and the server SHALL send every player `guess_result` (`{"player_id", "guess", "correct", "tally": {"yes", "no"}}`); when the guess is right, the guesser's copy SHALL also carry `identity`, the identity that was picked for them. A player who guessed right SHALL take no more turns and SHALL keep voting on other players' questions and guesses.

#### Scenario: A right guess reveals the identity
- **WHEN** in a three-player game a player guesses and both others vote `yes`
- **THEN** every player receives `guess_result` with `correct` = true, and only the guesser's copy carries their picked `identity`

#### Scenario: A wrong guess passes the turn
- **WHEN** in a three-player game a player guesses and both others vote `no`
- **THEN** every player receives `guess_result` with `correct` = false and the turn passes to the next player

#### Scenario: A tie is a wrong guess
- **WHEN** in a three-player game a player guesses and the two others vote one `yes` and one `no`
- **THEN** every player receives `guess_result` with `correct` = false

#### Scenario: not_sure on a guess
- **WHEN** a player votes `not_sure` on a guess
- **THEN** they receive an `error` with code `bad_vote` and the guess tally is unchanged

### Requirement: The game ends when everyone has guessed right
The game SHALL end once every player has guessed their identity right, and the server SHALL send every player `game_ended` (`{"reason": "all_guessed"}`). After that, `ask`, `vote`, `guess` and `pick_identity` for that game SHALL get an `error` with code `no_game`.

#### Scenario: Last right guess ends the game
- **WHEN** the last player who has not guessed right guesses right
- **THEN** every player receives `guess_result` and then `game_ended` with reason `all_guessed`

#### Scenario: Messages after the end
- **WHEN** a player sends `ask` after the game has ended
- **THEN** they receive an `error` with code `no_game`

### Requirement: A player who leaves ends the game
Until reconnecting is specified in its own change, when a player in a running game disconnects or leaves the room, the server SHALL end that game and send every remaining player `game_ended` (`{"reason": "player_left", "player_id"}`), so nobody waits for a vote that will never come.

#### Scenario: Disconnect mid-game
- **WHEN** a player's connection closes while a game is running in their room
- **THEN** every other player in the room receives `game_ended` with reason `player_left` naming that player

### Requirement: Game messages outside a game
A game message (`pick_identity`, `ask`, `vote`, `guess`) from a client that is not in a room with a running game SHALL get an `error` with code `no_game`, and the connection SHALL stay open.

#### Scenario: Ask without a game
- **WHEN** a connected client that is not in any game sends `ask`
- **THEN** it receives an `error` with code `no_game` and stays connected

### Requirement: Additive to protocol v1
The game messages SHALL use the existing v1 envelope (`v` = 1) and SHALL NOT change `hello`, `error` or how the server treats any message an existing client sends.

#### Scenario: Existing clients are unaffected
- **WHEN** a client that only knows `hello` and `error` connects and sends an unknown type
- **THEN** it receives `hello` with `data.protocol` = 1 first and an `error` with code `unknown_type`, exactly as before
