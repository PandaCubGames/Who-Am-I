#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Copyright (C) 2026 PandaCubGames
#
# Installs the development tools this repository needs and enables the git
# hooks. Safe to run again: it only installs what is missing.
#
#   scripts/setup-dev.sh
#
# Needs already on the machine: git, Go, Node.js with npm, and uv or pipx.
# It does not set up commit signing, the commit identity or GitHub access;
# those need the owner's own keys and are described in AGENTS.md.

set -euo pipefail

cd "$(dirname "$0")/.."

say() { printf '\n==> %s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

export PATH="$HOME/go/bin:$HOME/.local/bin:$PATH"

# --- Versions pinned elsewhere in the repository ---------------------------
# Read them from where they are already pinned, so this script cannot drift.

# Go: the minimum version in go.mod.
min_go="$(awk '$1 == "go" { print $2; exit }' go.mod)"
[ -n "$min_go" ] || die "no Go version found in go.mod"

# Commitizen: the rev of its hook in .pre-commit-config.yaml (v4.19.3 -> 4.19.3).
cz_version="$(awk '/commitizen-tools\/commitizen/ { found = 1 }
                   found && /rev:/ { sub(/^v/, "", $2); print $2; exit }' \
                   .pre-commit-config.yaml)"
[ -n "$cz_version" ] || die "no Commitizen version found in .pre-commit-config.yaml"

# OpenSpec: the CLI version that generated the checked-in skills.
openspec_version="$(sed -n 's/^ *generatedBy: *"\(.*\)"/\1/p' \
                    .claude/skills/openspec-propose/SKILL.md | head -n 1)"
[ -n "$openspec_version" ] || die "no OpenSpec version found in the generated skills"

# --- Go ----------------------------------------------------------------------
say "Go ($min_go or newer)"
have go || die "Go is not installed; get it from https://go.dev/dl/"
go_version="$(go version | awk '{ sub(/^go/, "", $3); print $3 }')"
lowest="$(printf '%s\n%s\n' "$min_go" "$go_version" | sort -V | head -n 1)"
[ "$lowest" = "$min_go" ] || die "Go $go_version is older than $min_go"

# --- OpenSpec ---------------------------------------------------------------
say "OpenSpec $openspec_version"
have npm || die "Node.js with npm is needed to install OpenSpec"
if [ "$(openspec --version 2>/dev/null || true)" != "$openspec_version" ]; then
    npm install --global --no-fund --no-audit "@fission-ai/openspec@$openspec_version"
fi
openspec config set telemetry.enabled false >/dev/null

# --- Commitizen and pre-commit ----------------------------------------------
say "Commitizen $cz_version and pre-commit"
if have uv; then
    uv tool install --quiet "commitizen==$cz_version"
    uv tool install --quiet pre-commit
elif have pipx; then
    pipx install --force "commitizen==$cz_version"
    pipx install pre-commit
else
    die "uv or pipx is needed to install Commitizen and pre-commit"
fi

# --- Git hooks --------------------------------------------------------------
say "Git hooks"
if git rev-parse --git-dir >/dev/null 2>&1; then
    pre-commit install --hook-type commit-msg --hook-type pre-commit
    # Download the hook environments now, so the first commit isn't slow.
    pre-commit install-hooks || warn "could not prepare the hook environments"
else
    warn "not a git checkout; hooks not enabled"
fi

# --- Dependencies -----------------------------------------------------------
say "Go dependencies"
go mod download || warn "could not download the Go dependencies"

say "Installed"
go version
printf 'openspec %s\n' "$(openspec --version)"
printf 'commitizen %s\n' "$(cz version)"
pre-commit --version
