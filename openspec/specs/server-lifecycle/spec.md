# server-lifecycle Specification

## Purpose

Running the game server as a single process: starting it on a configured address and shutting it down gracefully without dropping clients mid-write.

## Requirements

### Requirement: Server starts on a configured address
The server SHALL listen for HTTP connections on an address the operator configures, and SHALL default to `:8080` when no address is given.

#### Scenario: Default address
- **WHEN** the server is started with no address configured
- **THEN** it listens on port 8080 on all interfaces

#### Scenario: Configured address
- **WHEN** the server is started with a listen address (e.g. `127.0.0.1:9000`)
- **THEN** it listens on exactly that address

#### Scenario: Address already in use
- **WHEN** the configured address cannot be bound
- **THEN** the server exits with a non-zero status and an error message naming the address

### Requirement: Graceful shutdown
The server SHALL shut down cleanly when it receives SIGINT or SIGTERM: it stops accepting new connections, closes open WebSocket connections with a going-away close message, and exits with status zero within a bounded time.

#### Scenario: Shutdown with open connections
- **WHEN** the server receives a shutdown signal while clients are connected
- **THEN** each open WebSocket connection receives a close frame before the process exits

#### Scenario: Shutdown with no connections
- **WHEN** the server receives a shutdown signal with no clients connected
- **THEN** the process exits with status zero without waiting for the full shutdown timeout

### Requirement: Health endpoint
The server SHALL answer `GET /healthz` with HTTP 200 and a small body while it is running, so operators and tests can tell it is up without opening a WebSocket.

#### Scenario: Health check while running
- **WHEN** a client requests `GET /healthz` on a running server
- **THEN** the response status is 200
