# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Project rules (`AGENTS.md`, imported by `CLAUDE.md`): branch-per-change workflow, owner-only merges, SemVer, testing rules, open source hygiene.
- Project overview: a Go server for the "Who Am I?" party game, WebSocket + versioned JSON protocol, server-authoritative state, rooms, single static binary, no external services.
- Commitizen (`.cz.toml`) and pre-commit hooks (`.pre-commit-config.yaml`): Conventional Commits, `gofmt` and `go vet` checks, secret scanning (gitleaks, private-key and large-file hooks), no commits to `main`.
- License: GPL-3.0-or-later (`LICENSE`, SPDX headers), license rules for dependencies and game content, and `ATTRIBUTION.md`.
- `README.md` and `CONTRIBUTING.md`.
- CI: GitHub Actions workflow that checks every commit merged to `main` (and PR titles) against Conventional Commits.
- `VERSION` file and this changelog.
- OpenSpec workflow: generated skills for Claude Code (`.claude/skills/`) and Codex (`.agents/skills/`), `/opsx:*` commands, `openspec/` config with the testing rules, and the `spec-writer` / `spec-implementer` subagent roles for both tools.
- Codex setup guide (`docs/codex-setup.md`).
- `scripts/setup-dev.sh`: installs Go tooling checks, OpenSpec, Commitizen and pre-commit at the pinned versions and enables the hooks.
- Go module scaffold (`go.mod`) and the `cmd/whoami-server` entry point stub.
- Agent rule: every new spec (OpenSpec change) is tracked as a GitHub issue, opened on the owner's approval and closed by the implementing PR.
- Agent rule: work picked up from an existing GitHub issue starts with an OpenSpec proposal that names the issue; implementation waits for the owner's approval.
