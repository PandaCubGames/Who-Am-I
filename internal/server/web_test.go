// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PandaCubGames/Who-Am-I/internal/protocol"
)

// TestServesTheBundledPage asserts that / serves the embedded page from
// the binary: status 200, HTML, and the page's app marker.
func TestServesTheBundledPage(t *testing.T) {
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("GET / Content-Type = %q, want text/html", ct)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	page := string(body)
	if !strings.Contains(page, `<main id="app">`) {
		t.Errorf("GET / body misses the app marker <main id=\"app\">")
	}
	if !strings.Contains(page, "<title>Who Am I?</title>") {
		t.Errorf("GET / body misses the page title")
	}
}

// TestPageAssetsAreServed asserts the page's script and stylesheet come
// from the same embedded filesystem.
func TestPageAssetsAreServed(t *testing.T) {
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	for _, path := range []string{"/app.js", "/style.css"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s status = %d, want 200", path, resp.StatusCode)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if !strings.Contains(string(body), "SPDX-License-Identifier: GPL-3.0-or-later") {
			t.Errorf("GET %s misses the license header", path)
		}
	}
}

// TestPageLeavesWSAndHealthzAlone asserts the page's catch-all route does
// not shadow /healthz or /ws: both answer exactly as before the page.
func TestPageLeavesWSAndHealthzAlone(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ts := httptest.NewServer(New(":0").Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read /healthz: %v", err)
	}
	if resp.StatusCode != http.StatusOK || string(body) != "ok\n" {
		t.Fatalf("GET /healthz = %d %q, want 200 \"ok\\n\"", resp.StatusCode, body)
	}

	conn := dialPastHello(t, ctx, ts)
	defer conn.CloseNow() //nolint:errcheck // test cleanup
	sendMessage(t, ctx, conn, protocol.TypeFindRooms, map[string]any{})
	wantMessage(t, ctx, conn, protocol.TypeRooms)
}
