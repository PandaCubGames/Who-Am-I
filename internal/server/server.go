// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

// Package server runs the Who Am I game server: the HTTP listener, the
// /ws WebSocket endpoint and the connection lifecycle.
package server

import (
	"net/http"

	"github.com/coder/websocket"
)

// Version is the server's version string, announced in the hello message.
// Releases override it at build time with -ldflags "-X ...server.Version=".
var Version = "dev"

// Server is the game server. Create one with New.
type Server struct {
	addr string
	mux  *http.ServeMux
}

// New returns a server that will listen on addr.
func New(addr string) *Server {
	s := &Server{addr: addr, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("/ws", s.handleWS)
	return s
}

// Handler returns the server's HTTP handler, so tests can serve it from
// net/http/httptest instead of binding a port.
func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		// Accept has already written an HTTP error response.
		return
	}
	_ = conn.Close(websocket.StatusNormalClosure, "")
}
