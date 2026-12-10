// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

// Package server runs the Who Am I game server: the HTTP listener, the
// /ws WebSocket endpoint and the connection lifecycle.
package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
	"github.com/coder/websocket"
)

// maxMessageBytes bounds the size of one client message. Game messages are
// tiny; the limit only bounds memory per connection. SetReadLimit closes a
// connection that exceeds it with close status 1009 (message too big),
// which the message-protocol spec documents as the one wire behavior.
const maxMessageBytes = 64 << 10

// shutdownTimeout bounds how long Run waits for the HTTP server to drain
// after the context is canceled.
const shutdownTimeout = 5 * time.Second

// Version is the server's version string, announced in the hello message.
// Releases override it at build time with -ldflags "-X ...server.Version=".
var Version = "dev"

// Server is the game server. Create one with New.
type Server struct {
	addr string
	mux  *http.ServeMux

	// Keepalive tuning; unexported so tests can shorten the intervals.
	pingInterval time.Duration
	pongTimeout  time.Duration

	mu           sync.Mutex
	ln           net.Listener
	conns        map[*websocket.Conn]struct{}
	shuttingDown bool
}

// New returns a server that will listen on addr.
func New(addr string) *Server {
	s := &Server{
		addr:         addr,
		mux:          http.NewServeMux(),
		pingInterval: 20 * time.Second,
		pongTimeout:  10 * time.Second,
		conns:        make(map[*websocket.Conn]struct{}),
	}
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("/ws", s.handleWS)
	return s
}

// Handler returns the server's HTTP handler, so tests can serve it from
// net/http/httptest instead of binding a port.
func (s *Server) Handler() http.Handler { return s.mux }

// Addr returns the address the server is listening on, or nil before Run
// has bound it. It lets a caller that asked for port 0 find the real port.
func (s *Server) Addr() net.Addr {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln == nil {
		return nil
	}
	return s.ln.Addr()
}

// Run listens on the server's address and serves until ctx is canceled,
// then shuts down gracefully: it stops accepting, closes every live
// WebSocket with close status 1001 (going away), drains the HTTP server
// and returns nil. A bind or serve failure returns the error instead.
func (s *Server) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.addr, err)
	}
	s.mu.Lock()
	s.ln = ln
	s.mu.Unlock()

	httpSrv := &http.Server{Handler: s.mux}
	serveErr := make(chan error, 1)
	go func() { serveErr <- httpSrv.Serve(ln) }()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve on %s: %w", s.addr, err)
	case <-ctx.Done():
	}

	shutCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	s.closeConns()
	if err := httpSrv.Shutdown(shutCtx); err != nil {
		httpSrv.Close() //nolint:errcheck // the drain already failed
	}
	return nil
}

// track registers a live connection and returns its deregistration. Once
// shutdown has started it refuses, atomically with closeConns' snapshot,
// and the caller must close the connection itself.
func (s *Server) track(conn *websocket.Conn) (func(), bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shuttingDown {
		return nil, false
	}
	s.conns[conn] = struct{}{}
	return func() {
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
	}, true
}

// closeConns marks the server as shutting down and tells every live
// client it is going away. WebSocket connections are hijacked from the
// HTTP server, so Shutdown would not touch them; the shuttingDown flag,
// set atomically with the snapshot, keeps later upgrades out.
func (s *Server) closeConns() {
	s.mu.Lock()
	s.shuttingDown = true
	conns := make([]*websocket.Conn, 0, len(s.conns))
	for conn := range s.conns {
		conns = append(conns, conn)
	}
	s.mu.Unlock()
	var wg sync.WaitGroup
	for _, conn := range conns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn.Close(websocket.StatusGoingAway, "server shutting down") //nolint:errcheck // best effort at shutdown
		}()
	}
	wg.Wait()
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	down := s.shuttingDown
	s.mu.Unlock()
	if down {
		http.Error(w, "server is shutting down", http.StatusServiceUnavailable)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// Clients are not web pages served by this server: browser,
		// terminal and native clients all connect from anywhere, and no
		// cookies or credentials exist to protect. Revisit if
		// authentication is ever added (see the websocket-connection spec).
		OriginPatterns: []string{"*"},
	})
	if err != nil {
		// Accept has already written an HTTP error response.
		return
	}
	s.serveConn(r.Context(), conn)
}

// serveConn owns one WebSocket connection from after the upgrade until it
// closes.
func (s *Server) serveConn(ctx context.Context, conn *websocket.Conn) {
	defer conn.CloseNow() //nolint:errcheck // closing an already-closed conn is fine

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Registration is atomic with the shutdown flag: an upgrade that
	// slipped past the handler's check while shutdown was starting is
	// turned away here, so no connection misses the going-away close
	// (http.Server.Shutdown never touches hijacked connections).
	untrack, ok := s.track(conn)
	if !ok {
		conn.Close(websocket.StatusGoingAway, "server shutting down") //nolint:errcheck // best effort at shutdown
		return
	}
	defer untrack()

	conn.SetReadLimit(maxMessageBytes)
	if err := send(ctx, conn, protocol.NewHello(Version)); err != nil {
		return
	}

	go s.keepalive(ctx, cancel, conn)

	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if err := send(ctx, conn, handleMessage(raw)); err != nil {
			return
		}
	}
}

// keepalive pings the connection at pingInterval and closes it when a pong
// does not arrive within pongTimeout, so dead clients do not accumulate.
// It stops when ctx ends, which also happens when the read loop returns.
func (s *Server) keepalive(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn) {
	ticker := time.NewTicker(s.pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pingCtx, pingCancel := context.WithTimeout(ctx, s.pongTimeout)
			err := conn.Ping(pingCtx)
			pingCancel()
			if err != nil {
				conn.CloseNow() //nolint:errcheck // the connection is already dead
				cancel()
				return
			}
		}
	}
}

// handleMessage turns one raw client message into the server's reply. An
// invalid message gets an error reply and the connection stays open.
func handleMessage(raw []byte) protocol.Message {
	m, err := protocol.Decode(raw)
	if err != nil {
		var de *protocol.DecodeError
		if errors.As(err, &de) {
			return protocol.NewError(de.Code, de.Reason)
		}
		return protocol.NewError(protocol.CodeBadMessage, "invalid message")
	}
	// No client message types exist yet; rooms and game messages arrive
	// in later changes and dispatch from here.
	return protocol.NewError(protocol.CodeUnknownType, fmt.Sprintf("unknown message type %q", m.Type))
}

// send encodes one message and writes it as a text frame.
func send(ctx context.Context, conn *websocket.Conn, m protocol.Message) error {
	raw, err := protocol.Encode(m)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, raw)
}
