// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
	"github.com/coder/websocket"
)

// dialWS connects a test client to the server behind ts, with optional
// extra headers.
func dialWS(t *testing.T, ctx context.Context, ts *httptest.Server, header http.Header) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(ts.URL, "http")
	conn, _, err := websocket.Dial(ctx, url+"/ws", &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatalf("dial %s/ws: %v", url, err)
	}
	return conn
}

// readMessage reads one text frame and decodes its envelope.
func readMessage(t *testing.T, ctx context.Context, conn *websocket.Conn) protocol.Message {
	t.Helper()
	typ, raw, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("message type = %v, want text", typ)
	}
	m, err := protocol.Decode(raw)
	if err != nil {
		t.Fatalf("server sent an invalid envelope %q: %v", raw, err)
	}
	return m
}

func TestHelloIsTheFirstMessage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	conn := dialWS(t, ctx, ts, nil)
	defer conn.CloseNow()

	m := readMessage(t, ctx, conn)
	if m.V != protocol.ProtocolVersion {
		t.Errorf("hello v = %d, want %d", m.V, protocol.ProtocolVersion)
	}
	if m.Type != protocol.TypeHello {
		t.Errorf("first message type = %q, want %q", m.Type, protocol.TypeHello)
	}
	var data protocol.HelloData
	if err := json.Unmarshal(m.Data, &data); err != nil {
		t.Fatalf("hello data: %v", err)
	}
	if data.Protocol != protocol.ProtocolVersion {
		t.Errorf("hello data.protocol = %d, want %d", data.Protocol, protocol.ProtocolVersion)
	}
	if data.Server != Version {
		t.Errorf("hello data.server = %q, want %q", data.Server, Version)
	}
}

func TestCrossOriginClientIsAccepted(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	header := http.Header{"Origin": []string{"https://game.example"}}
	conn := dialWS(t, ctx, ts, header)
	defer conn.CloseNow()

	if m := readMessage(t, ctx, conn); m.Type != protocol.TypeHello {
		t.Fatalf("cross-origin client got %q, want %q", m.Type, protocol.TypeHello)
	}
}

func TestOversizedMessageClosesTheConnection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	conn := dialWS(t, ctx, ts, nil)
	defer conn.CloseNow()
	readMessage(t, ctx, conn) // hello

	big := strings.Repeat("a", maxMessageBytes+1)
	if err := conn.Write(ctx, websocket.MessageText, []byte(big)); err != nil {
		t.Fatalf("write oversized message: %v", err)
	}
	// The server must close the connection; the next read fails with a
	// policy-violation close status.
	_, _, err := conn.Read(ctx)
	if err == nil {
		t.Fatal("connection survived an oversized message")
	}
	if status := websocket.CloseStatus(err); status != websocket.StatusMessageTooBig && status != websocket.StatusPolicyViolation {
		t.Fatalf("close status = %v, want policy violation or message too big", status)
	}
}
