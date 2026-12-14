## ADDED Requirements

### Requirement: The server serves the bundled page
The server SHALL embed the `web/` page into the binary and serve it at `/` (`GET /` answers 200 with the page's HTML). `/ws` and `GET /healthz` SHALL keep working exactly as specified.

#### Scenario: The page comes from the binary
- **WHEN** a browser requests `/` from a running server
- **THEN** it receives the bundled page with status 200, and `/healthz` and `/ws` still answer as before

### Requirement: Lobby screen
The page SHALL open on a lobby where the player enters their name and either creates a room (room name, optional password) or joins one by its 4-letter code (asking for the password when the listing says the room has one). It SHALL send the matching `create_room` or `join_room` and move to the waiting room on `room_joined`; an `error` reply SHALL be shown next to the field it concerns, staying on the lobby.

#### Scenario: Create from the lobby
- **WHEN** a player enters a name and creates a room
- **THEN** the page sends `create_room` and, on `room_joined`, shows the waiting room with the new room's code

#### Scenario: A wrong password stays on the lobby
- **WHEN** a join is answered with `error` code `bad_password`
- **THEN** the lobby stays, saying the password was wrong

### Requirement: Waiting room
The waiting room SHALL show the room code to share, the roster from the latest `room_joined`/`room_update` in seat order with disconnected members marked, and who the host is. The host, and only the host, SHALL see a start button that sends `start_game`.

#### Scenario: The roster follows room_update
- **WHEN** another player joins and a `room_update` arrives
- **THEN** the waiting room's roster shows the new member at the end, without a reload

### Requirement: The game table
During a game the page SHALL render only what the server sent: every other player's identity card from `game_started` with the own card as "?", the current player marked from `turn`, the latest `question_asked` or `guess_made` in the middle, and each `votes`/`guess_result` tally and the `game_ended` outcome as they arrive.

#### Scenario: Your own card stays hidden
- **WHEN** `game_started` arrives
- **THEN** the page shows every other player's identity and renders the player's own card as "?", because the server never sent their identity

### Requirement: Acting in the game
The page SHALL offer ask-and-guess controls only on the player's own turn, and voting buttons on the open question or guess to every player except its asker or guesser: `yes`/`no`/`not_sure` on a question, `yes`/`no` on a guess.

#### Scenario: Voting on a question
- **WHEN** another player's `question_asked` is on the table
- **THEN** the page offers yes, no and not sure, sends the chosen `vote`, and shows the tally when `votes` arrives

### Requirement: Per-player history
The page SHALL let the player open any player's history — that player's questions with their tallies and guesses with their results — rebuilt entirely from the `question_asked`, `votes`, `guess_made` and `guess_result` messages received in this game.

#### Scenario: History after a few turns
- **WHEN** a game has seen two questions and a wrong guess from one player
- **THEN** that player's history lists the two questions with tallies and the guess marked wrong

### Requirement: Choosing the server
When the page's URL carries a `server` query parameter, the page SHALL connect to that address and remember it, so a shared link can point the page at a chosen server. Otherwise it SHALL connect to `/ws` on its own origin when it was served by the game server, and SHALL otherwise ask for a server address (remembered locally). Given addresses are dialed with `wss://` (or `ws://` for plain-HTTP hosts).

#### Scenario: Same origin by default
- **WHEN** the page served by the game server itself is opened
- **THEN** it connects to `/ws` on that origin without asking for an address

#### Scenario: A link carries the server address
- **WHEN** the page is opened with `?server=192.168.0.5:8080`
- **THEN** it connects to that server without asking, and the address is prefilled on the next visit

### Requirement: Connection status
The page SHALL show a connection status chip. When the connection closes, the page SHALL say so and offer to reload; it SHALL NOT claim the seat survives, until reconnecting exists server-side.

#### Scenario: The connection drops
- **WHEN** the WebSocket closes mid-game
- **THEN** the chip shows disconnected and the page offers a reload, without pretending the seat is kept
