// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

package server

import (
	"regexp"
	"strings"
	"testing"

	"github.com/PandaCubGames/Who-Am-I/web"
)

// pageFile reads one of the embedded page files as a string.
func pageFile(t *testing.T, name string) string {
	t.Helper()
	src, err := web.Files.ReadFile(name)
	if err != nil {
		t.Fatalf("read embedded %s: %v", name, err)
	}
	return string(src)
}

// handlerBody returns the lines of one dispatch-table handler in src:
// from the line "  <name>(d) {" through the next line that is exactly
// "  },".
func handlerBody(t *testing.T, src, name string) string {
	t.Helper()
	lines := strings.Split(src, "\n")
	start := -1
	for i, line := range lines {
		if line == "  "+name+"(d) {" {
			start = i
			break
		}
	}
	if start == -1 {
		t.Fatalf("handler %q not found in app.js", name)
	}
	for i := start + 1; i < len(lines); i++ {
		if lines[i] == "  }," {
			return strings.Join(lines[start:i+1], "\n")
		}
	}
	t.Fatalf("handler %q in app.js has no closing \"  },\" line", name)
	return ""
}

// functionBody returns the lines of one top-level function in src: from
// the first line starting with "function <name>(" through the next line
// that is exactly "}".
func functionBody(t *testing.T, src, name string) string {
	t.Helper()
	lines := strings.Split(src, "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "function "+name+"(") {
			start = i
			break
		}
	}
	if start == -1 {
		t.Fatalf("function %q not found in app.js", name)
	}
	for i := start + 1; i < len(lines); i++ {
		if lines[i] == "}" {
			return strings.Join(lines[start:i+1], "\n")
		}
	}
	t.Fatalf("function %q in app.js has no closing \"}\" line", name)
	return ""
}

// TestPageScriptFindsItsElements is a guard: every element id the page's
// script looks up must exist in the markup, so a renamed id cannot
// silently break a screen.
func TestPageScriptFindsItsElements(t *testing.T) {
	js := pageFile(t, "app.js")
	html := pageFile(t, "index.html")

	ids := map[string]bool{}
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`\$\("([a-z][a-z0-9-]*)"\)`),
		regexp.MustCompile(`fieldError\("([a-z][a-z0-9-]*)"`),
	} {
		for _, m := range re.FindAllStringSubmatch(js, -1) {
			ids[m[1]] = true
		}
	}

	if len(ids) < 10 {
		t.Fatalf("found only %d element ids in app.js; the guard's patterns no longer match the page", len(ids))
	}
	for id := range ids {
		if !strings.Contains(html, `id="`+id+`"`) {
			t.Errorf("app.js reads element %q, but index.html has no id=%q", id, id)
		}
	}
}
