// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

// Package web holds the bundled reference client: one static page,
// embedded into the server binary so the single-file distribution rule
// holds. go:embed can only reach files inside this package's directory,
// which is why the embed lives here and not in internal/server, which
// serves it.
package web

import "embed"

// Files is the page as served at /: index.html, app.js and style.css.
//
//go:embed index.html app.js style.css
var Files embed.FS
