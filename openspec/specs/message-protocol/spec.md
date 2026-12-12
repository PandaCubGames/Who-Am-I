# message-protocol Specification

## Purpose

The versioned JSON envelope that every message between clients and the server uses, so all current and future clients speak one evolvable protocol.

## Requirements

### Requirement: Versioned JSON envelope
Every message in either direction SHALL be a single JSON object with the fields `v` (integer protocol version), `type` (non-empty string naming the message kind) and `data` (object with the message's payload, which MAY be empty). The current protocol version is 1.

#### Scenario: Server messages carry the envelope
- **WHEN** the server sends any message to a client
- **THEN** the message is a JSON object with `v` = 1, a non-empty `type`, and a `data` object

### Requirement: Hello on connect
Immediately after a WebSocket connection is established, the server SHALL send a `hello` message whose data carries the protocol version and the server's version string, so every client can check compatibility before doing anything else.

#### Scenario: First message is hello
- **WHEN** a client connects to `/ws`
- **THEN** the first message it receives is a `hello` with `data.protocol` = 1 and a non-empty `data.server` version string

### Requirement: Invalid messages get an error reply
When a client sends a message that is not valid JSON, does not match the envelope, carries an unsupported protocol version, or names an unknown `type`, the server SHALL reply with an `error` message naming a machine-readable error code, and SHALL keep the connection open.

#### Scenario: Malformed JSON
- **WHEN** a client sends text that is not valid JSON
- **THEN** the server replies with an `error` message with code `bad_message` and the connection stays open

#### Scenario: Unsupported protocol version
- **WHEN** a client sends an envelope with `v` other than 1
- **THEN** the server replies with an `error` message with code `unsupported_protocol`

#### Scenario: Unknown message type
- **WHEN** a client sends a valid envelope with a `type` the server does not know
- **THEN** the server replies with an `error` message with code `unknown_type`

### Requirement: Oversized messages are rejected
The server SHALL enforce a maximum message size; a client message over the limit closes that client's connection with close code 1009 (message too big), without affecting other connections.

#### Scenario: Message over the limit
- **WHEN** a client sends a message larger than the server's limit
- **THEN** that connection is closed with close code 1009 (message too big) and other connections are unaffected
