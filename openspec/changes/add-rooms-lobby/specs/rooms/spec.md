## ADDED Requirements

### Requirement: Creating a room
A connected client SHALL create a room with `create_room` (`{"name": "...", "player_name": "...", "password"?: "..."}`). The server SHALL create the room with a unique, server-generated code of 4 uppercase letters, seat the creator as its first member and host, and answer with `room_joined`.

#### Scenario: Create a room
- **WHEN** a client sends `create_room` with name "Friday night" and player name "Ana"
- **THEN** it receives `room_joined` with a 4-letter code, the room name, its own `player_id`, itself as `host` and a roster of one connected member named "Ana"

#### Scenario: Codes are unique
- **WHEN** many rooms are created
- **THEN** every live room has a different 4-letter code

### Requirement: Field limits
In `create_room` and `join_room`, the room name SHALL be 1–50 characters, the player name 1–30 and the password, when given, 1–100, counted in Unicode code points after trimming spaces. A missing, empty or overlong field SHALL get an `error` with code `bad_message` and change nothing.

#### Scenario: Bad fields
- **WHEN** a client sends `create_room` with an empty room name or an overlong player name
- **THEN** it receives an `error` with code `bad_message` and no room is created

### Requirement: Finding rooms
A client SHALL ask for rooms with `find_rooms` (`{"query"?: "..."}`). The server SHALL answer only the asker with `rooms` (`{"rooms": [{"code", "name", "players", "has_password"}]}`): up to 50 rooms, newest first, where `players` counts the room's members. A query SHALL filter to rooms whose code matches it exactly or whose name contains it, both case-insensitive; a missing or empty query SHALL list all. No message SHALL ever carry a room's password.

#### Scenario: Find by name
- **WHEN** rooms "Friday night" and "Office" exist and a client sends `find_rooms` with query "friday"
- **THEN** it receives `rooms` listing only "Friday night", with its code, member count and whether it has a password

#### Scenario: Find by code
- **WHEN** a room with code "ABCD" exists and a client sends `find_rooms` with query "abcd"
- **THEN** it receives `rooms` listing that room

#### Scenario: List all
- **WHEN** a client sends `find_rooms` with no query
- **THEN** it receives `rooms` listing the newest rooms, at most 50

### Requirement: Joining a room
A client SHALL join a room with `join_room` (`{"code": "...", "player_name": "...", "password"?: "..."}`), matching the code case-insensitively against live rooms and giving the room's password when it has one. The server SHALL seat the joiner at the end of the seat order, answer the joiner with `room_joined` and send every other member `room_update`.

#### Scenario: Join with the right password
- **WHEN** a client joins a password-protected room with the right code, a free player name and the right password
- **THEN** it receives `room_joined` with the roster and every other member receives `room_update` listing the joiner last

### Requirement: Join errors
An unknown code SHALL get an `error` with code `room_not_found`; a missing or wrong password SHALL get `bad_password`; a player name a member of the room already has SHALL get `name_taken`; `create_room` or `join_room` from a connection already in a room SHALL get `already_in_room`. Every error SHALL change nothing.

#### Scenario: Wrong password
- **WHEN** a client joins a password-protected room with a wrong or missing password
- **THEN** it receives an `error` with code `bad_password` and the room is unchanged

#### Scenario: Unknown code
- **WHEN** a client sends `join_room` with a code no live room has
- **THEN** it receives an `error` with code `room_not_found`

#### Scenario: Taken player name
- **WHEN** a client joins a room using a player name a member of that room already has
- **THEN** it receives an `error` with code `name_taken` and the room is unchanged

#### Scenario: Already in a room
- **WHEN** a client that is in a room sends `create_room` or `join_room`
- **THEN** it receives an `error` with code `already_in_room` and stays where it is

### Requirement: The lobby roster
The server SHALL keep each room's members in seat order (join order) and SHALL send every member `room_update` (`{"code", "name", "host", "players": [{"player_id", "name", "connected"}]}`) whenever the roster changes: a member joins, a member's connection state changes, or the host changes. `host` SHALL name a member's `player_id`.

#### Scenario: Roster updates on join
- **WHEN** a third player joins a room of two
- **THEN** both earlier members receive `room_update` with three players in join order and the joiner receives the same roster in `room_joined`

#### Scenario: Rooms do not touch each other
- **WHEN** a player joins room "ABCD" while room "EFGH" has members
- **THEN** no member of "EFGH" receives any message

### Requirement: A member who disconnects in the lobby is removed
When a member's connection closes while the room waits to start, the server SHALL remove the member from the room and send the remaining members `room_update` (the owner's rule of 2026-12-14). Their seat is gone and their name is free again. In the lobby every listed member is `connected: true`; the flag exists for the game change, where a mid-game disconnect keeps the seat.

#### Scenario: Disconnect in the lobby
- **WHEN** a member of a three-player room disconnects
- **THEN** the other two receive `room_update` listing only the two of them, in their original seat order

#### Scenario: The name is free again
- **WHEN** a member named "Ana" disconnected from the lobby and a new client joins that room with player name "Ana"
- **THEN** the joiner is seated at the end of the seat order

### Requirement: The host
The room's creator SHALL be its host. When the host leaves the lobby, the server SHALL make the longest-seated remaining member the host and announce it in the next `room_update`; when the room is left with no members, the next player to join it SHALL become its host.

#### Scenario: Host handover on disconnect
- **WHEN** the host of a three-player room disconnects
- **THEN** the remaining members receive `room_update` naming the second-seated member as `host`

#### Scenario: Joining a room everyone left
- **WHEN** every member has left a room and a new player joins it by code before it expires
- **THEN** the joiner receives `room_joined` naming themselves as `host`

### Requirement: Empty rooms expire
A room SHALL count as empty while it has no members. The server SHALL remove a room that has been empty for two hours; a removed room's code SHALL stop matching `join_room` and `find_rooms`. A join SHALL clear the emptiness.

#### Scenario: Empty room expires after two hours
- **WHEN** a room has had no members for two hours
- **THEN** the room is removed, `find_rooms` stops listing it and `join_room` with its code gets `room_not_found`

#### Scenario: An empty room still joinable before expiry
- **WHEN** a room lost its last member less than two hours ago
- **THEN** `find_rooms` still lists the room and a new player can still join it by code

### Requirement: Additive to protocol v1
The room messages SHALL use the existing v1 envelope (`v` = 1) and SHALL NOT change `hello`, `error` or how the server treats any message an existing client sends.

#### Scenario: Existing clients are unaffected
- **WHEN** a client that only knows `hello` and `error` connects and sends an unknown type
- **THEN** it receives `hello` with `data.protocol` = 1 first and an `error` with code `unknown_type`, exactly as before
