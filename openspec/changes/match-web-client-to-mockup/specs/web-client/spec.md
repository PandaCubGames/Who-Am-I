# Spec Delta

## Purpose

The bundled browser page: how the server serves it, how it looks, its screens, what it does with each protocol v1 message, and its connection behavior.

## ADDED Requirements

### Requirement: The page follows the approved design language
The page SHALL use the approved mockup's look: a `#F4F5FA` page background, content on white cards with rounded corners, indigo `#4F46E5` primary buttons, and pill-shaped chips. Every button and text input SHALL be at least 44px tall, and the vote buttons at least 52px tall.

#### Scenario: Touch targets on a phone
- **WHEN** the lobby, the waiting room and the game table are rendered at a 390px-wide viewport
- **THEN** every visible button and text input is at least 44px tall, and each vote button is at least 52px tall

#### Scenario: The stylesheet carries the design tokens
- **WHEN** the served `style.css` is read
- **THEN** it defines the page background `#F4F5FA`, the primary `#4F46E5`, the turn orange `#EA7A1F`, the yes green `#1E7A46` and the no red `#B42318`

### Requirement: Web fonts load without blocking the page
The page SHALL load Space Grotesk (headings), Inter (body text) and JetBrains Mono (room codes) from Google Fonts with one stylesheet link that does not block rendering. Every font stack SHALL end in system fallback fonts, so the page renders and plays normally when the font servers cannot be reached.

#### Scenario: The fonts are linked
- **WHEN** the served page is read
- **THEN** it links one Google Fonts stylesheet naming Inter, Space Grotesk and JetBrains Mono with `display=swap`, loaded without blocking rendering

#### Scenario: Offline play
- **WHEN** requests to `fonts.googleapis.com` and `fonts.gstatic.com` fail
- **THEN** the page still renders in system fonts, connects to the server and can create a room

### Requirement: Google Fonts is the only external resource
Apart from the Google Fonts stylesheet and the font files it names, the page SHALL NOT load anything from a host other than the one serving it. It SHALL use no JavaScript library and no build step.

#### Scenario: No other external URL
- **WHEN** the served `index.html`, `style.css` and `app.js` are scanned for `http://` and `https://` URLs
- **THEN** every URL found points to `fonts.googleapis.com` or `fonts.gstatic.com`

### Requirement: Players sit around a round table
During a game the page SHALL draw a round table and seat every player from `game_started` around it, in seat order, with the player's own seat at the bottom. Each seat SHALL show, from top to bottom, the player's identity card, a colored avatar circle with the player's initial, and a name pill. Seats SHALL NOT overlap for 2 to 8 players.

#### Scenario: Own seat at the bottom
- **WHEN** a four-player game starts
- **THEN** the table shows four seats and the player's own seat is the lowest one on the table

#### Scenario: Eight players fit
- **WHEN** an eight-player game starts and the page is rendered at 1280px and at 390px viewport width
- **THEN** all eight seats are visible and no two seats overlap

### Requirement: Identity cards at the seats
The own seat's card SHALL be dark and show "?" until the player's own correct guess reveals their identity. Every other seat's card SHALL be cream and show that player's identity from `game_started`. Cards SHALL be drawn slightly tilted.

#### Scenario: Own card hidden, others shown
- **WHEN** `game_started` arrives
- **THEN** the own seat's card shows "?" and every other seat's card shows the identity the server sent for that player

#### Scenario: Own card revealed
- **WHEN** a `guess_result` with `correct` true and an `identity` arrives for the player's own guess
- **THEN** the own seat's card shows that identity

### Requirement: The latest event sits in the middle of the table
The middle of the table SHALL show the latest question or guess: who asked or guessed, the question or guess text, and the result line — "Waiting for everyone to vote" while votes are open, then the tally from `votes` or the verdict and tally from `guess_result`. A `turn` message SHALL NOT clear it.

#### Scenario: A question and its tally
- **WHEN** `question_asked` and then its `votes` arrive
- **THEN** the middle of the table shows the asker, the question text and the yes, no and not sure counts, and still shows them after the following `turn`

### Requirement: The turn marker
The current player's avatar SHALL carry an orange `#EA7A1F` ring and no other avatar SHALL. A pill next to the room title SHALL read "Your turn" on the player's own turn and "<name> is asking" otherwise. Both SHALL follow `game_started` and every `turn` message.

#### Scenario: The turn moves
- **WHEN** a `turn` message names another player
- **THEN** only that player's avatar has the orange ring and the pill reads "<that player's name> is asking"

#### Scenario: Own turn
- **WHEN** a `turn` message names the player
- **THEN** the pill reads "Your turn" and the ask-and-guess controls are shown

### Requirement: The vote panel
While a question is open, every player except its asker SHALL see an orange-framed "Your vote" panel showing the question in large text, the line "You can see <asker>'s card: <identity>. Answer for them." with the asker's identity from `game_started`, and a green Yes, a red No and a neutral Not sure button. Casting a vote SHALL send one `vote` and close the panel.

#### Scenario: Voting on a question
- **WHEN** another player's `question_asked` arrives
- **THEN** the panel shows the question, names that player's identity, and offers Yes, No and Not sure; clicking one sends a single `vote` and the panel closes

#### Scenario: The asker gets no panel
- **WHEN** the player's own `question_asked` arrives
- **THEN** no vote panel is shown to that player

### Requirement: The vote panel on a guess
While a guess is open, every player except the guesser SHALL see the same panel showing the guess in large text instead of a question, the guesser's identity from `game_started`, and only the Yes and No buttons.

#### Scenario: Voting on a guess
- **WHEN** another player's `guess_made` arrives
- **THEN** the panel shows the guess and that player's identity and offers only Yes and No

### Requirement: Question history is always visible
During a game the page SHALL always show a "Question history" section with one tab per player (avatar dot and name, the selected tab highlighted in indigo) and a detail box listing the selected player's questions with their tallies and guesses with their results, rebuilt from the messages of this game. The own tab SHALL be selected when the game starts.

#### Scenario: Switching tabs
- **WHEN** a game has seen two questions from one player and the player selects that player's tab
- **THEN** the detail box lists both questions with their tallies and the tab is highlighted

#### Scenario: Visible without clicking
- **WHEN** `game_started` arrives
- **THEN** the history section is visible with the own tab selected, and it offers no Close button

### Requirement: Name pills select the history tab
Clicking a seat's name pill at the table SHALL select that player's tab in the question history.

#### Scenario: Clicking a name at the table
- **WHEN** the player clicks another seat's name pill
- **THEN** that player's history tab becomes the selected one and the detail box shows that player's history

### Requirement: The connection chip shows the versions
After `hello`, the connection chip SHALL read "Connected · protocol v<protocol> · server <server>" with the values from `hello`, on a green fill. While connecting it SHALL read "Connecting…" on an amber fill, and after the connection closes "Disconnected" on a red fill.

#### Scenario: Versions from hello
- **WHEN** `hello` arrives with `protocol` 1 and `server` "0.1.0"
- **THEN** the chip reads "Connected · protocol v1 · server 0.1.0"

### Requirement: Leaving a room from the page
The waiting room SHALL offer a "Leave" button and the game table a "Leave game" button. Leaving SHALL close the WebSocket, send no protocol message, and return the page to the lobby on a fresh connection to the same server, without showing the disconnected screen.

#### Scenario: Leave the waiting room
- **WHEN** a player in the waiting room clicks Leave
- **THEN** the page closes its connection without sending a message, the other members' roster drops that player, and the page shows the lobby again

#### Scenario: Leave a running game
- **WHEN** a player at the table clicks Leave game and confirms
- **THEN** the page closes its connection, the others see that seat marked disconnected, and the page shows the lobby again
