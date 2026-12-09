// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
	"github.com/coder/websocket"
)

// sendRaw writes one raw text frame from the test client.
func sendRaw(t *testing.T, ctx context.Context, conn *websocket.Conn, raw string) {
	t.Helper()
	if err := conn.Write(ctx, websocket.MessageText, []byte(raw)); err != nil {
		t.Fatalf("write %q: %v", raw, err)
	}
}

// expectError reads one message and asserts it is an error with the code.
func expectError(t *testing.T, ctx context.Context, conn *websocket.Conn, code protocol.ErrorCode) {
	t.Helper()
	m := readMessage(t, ctx, conn)
	if m.Type != protocol.TypeError {
		t.Fatalf("reply type = %q, want %q", m.Type, protocol.TypeError)
	}
	var data protocol.ErrorData
	if err := json.Unmarshal(m.Data, &data); err != nil {
		t.Fatalf("error data: %v", err)
	}
	if data.Code != code {
		t.Fatalf("error code = %q, want %q", data.Code, code)
	}
}

func TestInvalidMessagesGetErrorRepliesAndTheConnectionSurvives(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	conn := dialWS(t, ctx, ts, nil)
	defer conn.CloseNow()
	readMessage(t, ctx, conn) // hello

	cases := []struct {
		name string
		raw  string
		code protocol.ErrorCode
	}{
		{"malformed JSON", `this is not json`, protocol.CodeBadMessage},
		{"missing type", `{"v":1,"data":{}}`, protocol.CodeBadMessage},
		{"unsupported version", `{"v":99,"type":"x","data":{}}`, protocol.CodeUnsupportedProtocol},
		{"unknown type", `{"v":1,"type":"no-such-type","data":{}}`, protocol.CodeUnknownType},
	}
	// One connection across every case proves each error leaves it open.
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sendRaw(t, ctx, conn, tc.raw)
			expectError(t, ctx, conn, tc.code)
		})
	}

	// And the connection still answers after the whole gauntlet.
	sendRaw(t, ctx, conn, `{"v":1,"type":"still-there?","data":{}}`)
	expectError(t, ctx, conn, protocol.CodeUnknownType)
}
