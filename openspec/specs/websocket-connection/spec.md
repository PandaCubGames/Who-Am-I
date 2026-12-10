# websocket-connection Specification

## Purpose

Accepting WebSocket connections from any kind of client (browser, terminal app, or other), keeping them alive, and closing them cleanly.

## Requirements

### Requirement: WebSocket endpoint
The server SHALL accept WebSocket upgrade requests at the path `/ws`. A request to `/ws` that is not a WebSocket upgrade SHALL be rejected with an HTTP error status without crashing the server.

#### Scenario: Successful upgrade
- **WHEN** a client sends a valid WebSocket upgrade request to `/ws`
- **THEN** the connection is upgraded and stays open until either side closes it

#### Scenario: Plain HTTP request to /ws
- **WHEN** a client sends an ordinary GET request to `/ws` without the WebSocket upgrade headers
- **THEN** the server responds with a 4xx status and keeps serving other connections

### Requirement: Any origin may connect
The server SHALL accept WebSocket connections regardless of the HTTP `Origin` header, because clients are not limited to one web page; browser, terminal and native clients all connect the same way.

#### Scenario: Cross-origin browser client
- **WHEN** a browser client connects to `/ws` from a different origin than the server
- **THEN** the connection is accepted

### Requirement: Keepalive
The server SHALL ping each open connection at a regular interval and SHALL close connections that fail to answer within a bounded time, so dead clients do not accumulate.

#### Scenario: Unresponsive client
- **WHEN** a connected client stops responding to pings
- **THEN** the server closes that connection within the keepalive timeout

#### Scenario: Responsive client stays connected
- **WHEN** a connected client answers pings but sends no other messages
- **THEN** the connection stays open

### Requirement: Clean close
When a client closes its connection, the server SHALL release everything it held for that connection and keep serving the others.

#### Scenario: Client disconnects
- **WHEN** one of several connected clients closes its connection
- **THEN** the other connections are unaffected and the server accepts new ones
