// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// Regression tests for the shutdown race: an upgrade that lands after
// closeConns snapshotted the registry used to escape the going-away
// close, because http.Server.Shutdown never touches hijacked
// connections. The deterministic halves of that overlap are pinned here:
// once shutdown has started, no new upgrade is accepted, and no new
// connection can register.

func TestUpgradeAfterShutdownStartsIsRefused(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s := New(":0")
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	before := dialWS(t, ctx, ts, nil)
	defer before.CloseNow()
	readMessage(t, ctx, before) // hello

	// closeConns waits for the client to echo the close frame, which the
	// client only does while reading, so shutdown runs concurrently with
	// the reads below (as it does under Run).
	closed := make(chan struct{})
	go func() {
		s.closeConns()
		close(closed)
	}()

	// The connection that was open when shutdown started got the
	// going-away close.
	_, _, err := before.Read(ctx)
	if err == nil {
		t.Fatal("connection survived shutdown")
	}
	if status := websocket.CloseStatus(err); status != websocket.StatusGoingAway {
		t.Fatalf("close status = %v (%v), want %v", status, err, websocket.StatusGoingAway)
	}

	select {
	case <-closed:
	case <-ctx.Done():
		t.Fatal("closeConns did not finish")
	}

	// A client arriving after shutdown started is turned away at the
	// upgrade, not silently dropped later.
	url := "ws" + ts.URL[len("http"):]
	conn, resp, err := websocket.Dial(ctx, url+"/ws", nil)
	if err == nil {
		conn.CloseNow()
		t.Fatal("upgrade succeeded after shutdown started")
	}
	if resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("upgrade after shutdown: response %+v, want HTTP %d", resp, http.StatusServiceUnavailable)
	}
}

func TestRegistrationAfterShutdownStartsIsRefused(t *testing.T) {
	// The window between the upgrade guard and registration is covered
	// by track itself refusing once shutdown has started; the caller
	// then closes the connection with going-away.
	s := New(":0")
	if cleanup, ok := s.track(nil); !ok {
		t.Fatal("track refused a connection before shutdown")
	} else {
		cleanup()
	}
	s.closeConns()
	if _, ok := s.track(nil); ok {
		t.Fatal("track accepted a connection after shutdown started")
	}
}
