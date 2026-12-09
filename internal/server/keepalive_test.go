// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package server

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
)

// newKeepaliveServer serves a Server with keepalive short enough to test.
func newKeepaliveServer() (*Server, *httptest.Server) {
	s := New(":0")
	s.pingInterval = 30 * time.Millisecond
	s.pongTimeout = 60 * time.Millisecond
	return s, httptest.NewServer(s.Handler())
}

func TestUnresponsiveClientIsClosed(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, ts := newKeepaliveServer()
	defer ts.Close()

	conn := dialWS(t, ctx, ts, nil)
	defer conn.CloseNow()
	readMessage(t, ctx, conn) // hello

	// The client library answers pings only while a read is in flight.
	// Not reading makes this client unresponsive, so the server must
	// close the connection once a pong misses the deadline. The read
	// below starts after that has happened and reports the close.
	time.Sleep(300 * time.Millisecond)
	readCtx, readCancel := context.WithTimeout(ctx, time.Second)
	defer readCancel()
	if _, _, err := conn.Read(readCtx); err == nil {
		t.Fatal("server kept an unresponsive client connected")
	}
}

func TestResponsiveClientStaysConnected(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, ts := newKeepaliveServer()
	defer ts.Close()

	conn := dialWS(t, ctx, ts, nil)
	defer conn.CloseNow()
	readMessage(t, ctx, conn) // hello

	// Keep a read pumping so the client answers pings; forward any
	// server message to the test.
	msgs := make(chan protocol.Message, 1)
	readErr := make(chan error, 1)
	go func() {
		for {
			_, raw, err := conn.Read(ctx)
			if err != nil {
				readErr <- err
				return
			}
			m, err := protocol.Decode(raw)
			if err != nil {
				readErr <- err
				return
			}
			msgs <- m
		}
	}()

	// Outlive several ping rounds while sending nothing.
	select {
	case err := <-readErr:
		t.Fatalf("responsive idle client was disconnected: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	// The connection still answers.
	sendRaw(t, ctx, conn, `{"v":1,"type":"still-there?","data":{}}`)
	select {
	case m := <-msgs:
		if m.Type != protocol.TypeError {
			t.Fatalf("reply type = %q, want %q", m.Type, protocol.TypeError)
		}
	case err := <-readErr:
		t.Fatalf("read after keepalive rounds: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("no reply after keepalive rounds")
	}
}
