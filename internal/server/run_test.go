// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package server

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
	"github.com/coder/websocket"
)

// waitForAddr polls until Run has bound its listener.
func waitForAddr(t *testing.T, s *Server) net.Addr {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if addr := s.Addr(); addr != nil {
			return addr
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("server never bound its listener")
	return nil
}

func TestRunClosesClientsOnShutdown(t *testing.T) {
	dialCtx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dialCancel()

	s := New("127.0.0.1:0")
	runCtx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- s.Run(runCtx) }()
	addr := waitForAddr(t, s)

	conn, _, err := websocket.Dial(dialCtx, "ws://"+addr.String()+"/ws", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.CloseNow()
	if m := readMessage(t, dialCtx, conn); m.Type != protocol.TypeHello {
		t.Fatalf("first message type = %q, want %q", m.Type, protocol.TypeHello)
	}

	stop()

	// The client sees the going-away close during its next read.
	_, _, err = conn.Read(dialCtx)
	if err == nil {
		t.Fatal("connection survived server shutdown")
	}
	if status := websocket.CloseStatus(err); status != websocket.StatusGoingAway {
		t.Fatalf("close status = %v (%v), want %v", status, err, websocket.StatusGoingAway)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v after a clean shutdown, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after shutdown")
	}
}

func TestRunWithNoClientsReturnsPromptly(t *testing.T) {
	s := New("127.0.0.1:0")
	runCtx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(runCtx) }()
	waitForAddr(t, s)

	start := time.Now()
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v, want nil", err)
		}
	case <-time.After(shutdownTimeout):
		t.Fatal("Run waited the full shutdown timeout with no clients connected")
	}
	if elapsed := time.Since(start); elapsed > shutdownTimeout/2 {
		t.Fatalf("idle shutdown took %v, want well under %v", elapsed, shutdownTimeout)
	}
}

func TestRunReportsOccupiedAddress(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("grab a port: %v", err)
	}
	defer ln.Close()

	s := New(ln.Addr().String())
	err = s.Run(context.Background())
	if err == nil {
		t.Fatal("Run bound an occupied address")
	}
	if !strings.Contains(err.Error(), ln.Addr().String()) {
		t.Fatalf("error %q does not name the address %s", err, ln.Addr().String())
	}
}
