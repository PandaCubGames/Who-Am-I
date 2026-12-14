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

	"encoding/json"

	"github.com/PandaCubGames/Who-Am-I/internal/game"
	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
	"github.com/PandaCubGames/Who-Am-I/internal/room"
	"github.com/PandaCubGames/Who-Am-I/web"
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

	rooms *room.Registry
	// members maps a room seat to its live connection, so a roster
	// change reaches everyone in the room. A disconnected seat has no
	// entry.
	members map[memberKey]*websocket.Conn
	// games holds each room's game by room code, the running one or the
	// last ended one. s.mu serializes all access to a game.
	games map[string]*game.Game
}

// memberKey names one seat in one room.
type memberKey struct {
	code     string
	playerID string
}

// session is one connection's room membership: empty until the client
// creates or joins a room.
type session struct {
	conn     *websocket.Conn
	roomCode string
	playerID string
}

// New returns a server that will listen on addr.
func New(addr string) *Server {
	s := &Server{
		addr:         addr,
		mux:          http.NewServeMux(),
		pingInterval: 20 * time.Second,
		pongTimeout:  10 * time.Second,
		conns:        make(map[*websocket.Conn]struct{}),
		rooms:        room.NewRegistry(nil, nil),
		members:      make(map[memberKey]*websocket.Conn),
		games:        make(map[string]*game.Game),
	}
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("/ws", s.handleWS)
	// The bundled reference client. net/http routing prefers the more
	// specific patterns above, so /ws and /healthz keep their routes.
	s.mux.Handle("/", http.FileServerFS(web.Files))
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

	sess := &session{conn: conn}
	defer s.dropMember(sess)

	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if err := s.handleMessage(ctx, sess, raw); err != nil {
			return
		}
	}
}

// dropMember handles a closing connection's member. In the lobby the
// player is removed from the room (the owner's rule). A player in a
// running game keeps their seat, marked disconnected, and the game goes on
// without them; their seat is cleared once that game ends. A connection
// that never joined a room has nothing to do.
func (s *Server) dropMember(sess *session) {
	if sess.roomCode == "" {
		return
	}
	code, playerID := sess.roomCode, sess.playerID
	s.mu.Lock()
	delete(s.members, memberKey{code: code, playerID: playerID})
	g := s.games[code]
	inGame := g != nil && !g.Done() && g.Has(playerID)
	s.mu.Unlock()

	if !inGame {
		state, ok := s.rooms.Leave(code, playerID)
		if !ok {
			return
		}
		s.broadcast(state, "")
		return
	}

	state, ok := s.rooms.Disconnect(code, playerID)
	if ok {
		s.broadcast(state, "")
	}
	s.mu.Lock()
	ds := s.collect(code, g, g.Disconnect(playerID))
	done := g.Done()
	s.mu.Unlock()
	s.deliverGame(ds)
	if done {
		s.finishGame(code, g)
	}
}

// broadcast sends a room_update with the given state to every connected
// member of the room except the player id in skip.
func (s *Server) broadcast(state protocol.RoomUpdateData, skip string) {
	msg := protocol.NewRoomUpdate(state)
	s.mu.Lock()
	conns := make([]*websocket.Conn, 0, len(state.Players))
	for _, p := range state.Players {
		if p.PlayerID == skip || !p.Connected {
			continue
		}
		if conn, ok := s.members[memberKey{code: state.Code, playerID: p.PlayerID}]; ok {
			conns = append(conns, conn)
		}
	}
	s.mu.Unlock()
	for _, conn := range conns {
		// A member whose write fails is dropped by its own read loop;
		// the broadcast moves on.
		send(context.Background(), conn, msg) //nolint:errcheck // best effort per member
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

// handleMessage handles one raw client message: it answers the sender and
// broadcasts roster changes to the sender's room. An invalid message gets
// an error reply and the connection stays open; the returned error is only
// about writing to the sender's connection.
func (s *Server) handleMessage(ctx context.Context, sess *session, raw []byte) error {
	m, err := protocol.Decode(raw)
	if err != nil {
		return send(ctx, sess.conn, errorFor(err))
	}
	switch m.Type {
	case protocol.TypeCreateRoom:
		return s.handleCreateRoom(ctx, sess, m.Data)
	case protocol.TypeJoinRoom:
		return s.handleJoinRoom(ctx, sess, m.Data)
	case protocol.TypeFindRooms:
		return s.handleFindRooms(ctx, sess, m.Data)
	case protocol.TypeStartGame:
		return s.handleStartGame(ctx, sess)
	case protocol.TypePickIdentity, protocol.TypeAsk, protocol.TypeVote, protocol.TypeGuess:
		return s.handleGameMessage(ctx, sess, m.Type, m.Data)
	default:
		return send(ctx, sess.conn, protocol.NewError(protocol.CodeUnknownType,
			fmt.Sprintf("unknown message type %q", m.Type)))
	}
}

func (s *Server) handleCreateRoom(ctx context.Context, sess *session, data []byte) error {
	if sess.roomCode != "" {
		return send(ctx, sess.conn, protocol.NewError(protocol.CodeAlreadyInRoom, "already in a room"))
	}
	d, err := protocol.DecodeCreateRoom(data)
	if err != nil {
		return send(ctx, sess.conn, errorFor(err))
	}
	code, playerID, state, err := s.rooms.Create(d.Name, d.PlayerName, d.Password)
	if err != nil {
		return send(ctx, sess.conn, protocol.NewError(protocol.CodeBadMessage, err.Error()))
	}
	s.enterRoom(sess, code, playerID)
	return send(ctx, sess.conn, protocol.NewRoomJoined(protocol.RoomJoinedData{
		PlayerID:       playerID,
		RoomUpdateData: state,
	}))
}

func (s *Server) handleJoinRoom(ctx context.Context, sess *session, data []byte) error {
	if sess.roomCode != "" {
		return send(ctx, sess.conn, protocol.NewError(protocol.CodeAlreadyInRoom, "already in a room"))
	}
	d, err := protocol.DecodeJoinRoom(data)
	if err != nil {
		return send(ctx, sess.conn, errorFor(err))
	}
	code, playerID, state, err := s.rooms.Join(d.Code, d.PlayerName, d.Password)
	if err != nil {
		return send(ctx, sess.conn, errorFor(err))
	}
	s.enterRoom(sess, code, playerID)
	if err := send(ctx, sess.conn, protocol.NewRoomJoined(protocol.RoomJoinedData{
		PlayerID:       playerID,
		RoomUpdateData: state,
	})); err != nil {
		return err
	}
	s.broadcast(state, playerID)
	return nil
}

func (s *Server) handleFindRooms(ctx context.Context, sess *session, data []byte) error {
	d, err := protocol.DecodeFindRooms(data)
	if err != nil {
		return send(ctx, sess.conn, errorFor(err))
	}
	return send(ctx, sess.conn, protocol.NewRooms(s.rooms.Find(d.Query)))
}

// delivery is one game message resolved to the connection it goes to.
type delivery struct {
	conn *websocket.Conn
	msg  protocol.Message
}

// collect resolves a game's outgoing messages to deliveries: one with a To
// goes to that player, one without goes to every connected player in the
// game. Callers hold s.mu; the sends happen after it is released.
func (s *Server) collect(code string, g *game.Game, outs []game.Outgoing) []delivery {
	var ds []delivery
	for _, o := range outs {
		ids := []string{o.To}
		if o.To == "" {
			ids = g.Recipients()
		}
		for _, id := range ids {
			if conn, ok := s.members[memberKey{code: code, playerID: id}]; ok {
				ds = append(ds, delivery{conn: conn, msg: o.Msg})
			}
		}
	}
	return ds
}

// deliverGame sends collected game messages. A member whose write fails is
// dropped by its own read loop; the delivery moves on.
func (s *Server) deliverGame(ds []delivery) {
	for _, d := range ds {
		send(context.Background(), d.conn, d.msg) //nolint:errcheck // best effort per member
	}
}

// handleStartGame starts a game in the sender's room: the room's connected
// members become the game's players.
func (s *Server) handleStartGame(ctx context.Context, sess *session) error {
	if sess.roomCode == "" {
		return send(ctx, sess.conn, protocol.NewError(protocol.CodeNoGame, "you are not in a room"))
	}
	state, ok := s.rooms.State(sess.roomCode)
	if !ok {
		return send(ctx, sess.conn, protocol.NewError(protocol.CodeNoGame, "you are not in a room"))
	}
	members := make([]game.Member, len(state.Players))
	for i, p := range state.Players {
		members[i] = game.Member{ID: p.PlayerID, Name: p.Name, Connected: p.Connected}
	}
	s.mu.Lock()
	g, outs, err := game.StartInRoom(s.games[sess.roomCode], sess.playerID, state.Host, members, nil)
	var ds []delivery
	if err == nil {
		s.games[sess.roomCode] = g
		ds = s.collect(sess.roomCode, g, outs)
	}
	s.mu.Unlock()
	if err != nil {
		return send(ctx, sess.conn, errorFor(err))
	}
	s.deliverGame(ds)
	return nil
}

// handleGameMessage routes pick_identity, ask, vote and guess to the
// sender's game. A sender who is not a player in a running game gets
// no_game, whether they are outside any room, in a room with no game, or
// joined the room while the game was running.
func (s *Server) handleGameMessage(ctx context.Context, sess *session, typ string, data json.RawMessage) error {
	s.mu.Lock()
	g := s.games[sess.roomCode]
	s.mu.Unlock()
	if sess.roomCode == "" || g == nil || g.Done() || !g.Has(sess.playerID) {
		return send(ctx, sess.conn, protocol.NewError(protocol.CodeNoGame, "you are not in a running game"))
	}
	var act func() ([]game.Outgoing, error)
	switch typ {
	case protocol.TypePickIdentity:
		d, err := protocol.DecodePickIdentity(data)
		if err != nil {
			return send(ctx, sess.conn, errorFor(err))
		}
		act = func() ([]game.Outgoing, error) { return g.Pick(sess.playerID, d.Identity) }
	case protocol.TypeAsk:
		d, err := protocol.DecodeAsk(data)
		if err != nil {
			return send(ctx, sess.conn, errorFor(err))
		}
		act = func() ([]game.Outgoing, error) { return g.Ask(sess.playerID, d.Text) }
	case protocol.TypeVote:
		d, err := protocol.DecodeVote(data)
		if err != nil {
			return send(ctx, sess.conn, errorFor(err))
		}
		act = func() ([]game.Outgoing, error) { return g.Vote(sess.playerID, d) }
	default: // protocol.TypeGuess
		d, err := protocol.DecodeGuess(data)
		if err != nil {
			return send(ctx, sess.conn, errorFor(err))
		}
		act = func() ([]game.Outgoing, error) { return g.Guess(sess.playerID, d.Name) }
	}
	s.mu.Lock()
	outs, gerr := act()
	var ds []delivery
	if gerr == nil {
		ds = s.collect(sess.roomCode, g, outs)
	}
	done := g.Done()
	s.mu.Unlock()
	if gerr != nil {
		return send(ctx, sess.conn, errorFor(gerr))
	}
	s.deliverGame(ds)
	if done {
		s.finishGame(sess.roomCode, g)
	}
	return nil
}

// finishGame clears the seats of players who disconnected during the game
// that just ended: outside a running game a disconnected player is removed
// from the room (the owner's lobby rule). The survivors see the roster.
func (s *Server) finishGame(code string, g *game.Game) {
	var state protocol.RoomUpdateData
	removed := false
	for _, id := range g.DisconnectedPlayers() {
		if st, ok := s.rooms.Leave(code, id); ok {
			state, removed = st, true
		}
	}
	if removed {
		s.broadcast(state, "")
	}
}

// enterRoom records which seat a connection holds, for broadcasts and for
// the disconnect when it closes.
func (s *Server) enterRoom(sess *session, code, playerID string) {
	sess.roomCode = code
	sess.playerID = playerID
	s.mu.Lock()
	s.members[memberKey{code: code, playerID: playerID}] = sess.conn
	s.mu.Unlock()
}

// errorFor turns a decode, room or game error into the error message to
// send.
func errorFor(err error) protocol.Message {
	var de *protocol.DecodeError
	if errors.As(err, &de) {
		return protocol.NewError(de.Code, de.Reason)
	}
	var re *game.RuleError
	if errors.As(err, &re) {
		return protocol.NewError(re.Code, re.Reason)
	}
	switch {
	case errors.Is(err, room.ErrRoomNotFound):
		return protocol.NewError(protocol.CodeRoomNotFound, "no room has that code")
	case errors.Is(err, room.ErrBadPassword):
		return protocol.NewError(protocol.CodeBadPassword, "wrong or missing password")
	case errors.Is(err, room.ErrNameTaken):
		return protocol.NewError(protocol.CodeNameTaken, "that player name is taken in the room")
	}
	return protocol.NewError(protocol.CodeBadMessage, "invalid message")
}

// send encodes one message and writes it as a text frame.
func send(ctx context.Context, conn *websocket.Conn, m protocol.Message) error {
	raw, err := protocol.Encode(m)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, raw)
}
