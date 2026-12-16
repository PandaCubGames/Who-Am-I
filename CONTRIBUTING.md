# Contributing to Who Am I

Thanks for your interest in helping! This guide explains how changes are made in this project. Please read it before opening a pull request.

## Quick start

Codex users should also read [Codex setup](docs/codex-setup.md).

**Shortcut:** `scripts/setup-dev.sh` does steps 1 and 2 for you. It checks your Go toolchain, installs OpenSpec, Commitizen and pre-commit at the versions this repository pins, and enables the hooks. It needs git, Go, Node.js with npm, and uv or pipx. It doesn't set up commit signing; see [Commit with Conventional Commits](#2-commit-with-conventional-commits).

1. **Install the tools:**
   - [Go](https://go.dev/dl/) at the version in `go.mod` or newer.
   - [Commitizen](https://commitizen-tools.github.io/commitizen/), for commit messages and validation:
     ```sh
     pipx install commitizen
     ```
   - [pre-commit](https://pre-commit.com/), for the automatic checks:
     ```sh
     pipx install pre-commit
     ```
2. **Clone the repo and enable the hooks** (once per clone):
   ```sh
   pre-commit install --hook-type commit-msg --hook-type pre-commit
   ```
3. **Build and run:**
   ```sh
   go run ./cmd/whoami-server
   ```

## Workflow

### 1. One branch per change

Never commit directly to `main`; the hooks will refuse. Start every change on a new branch from an up-to-date `main`:

```sh
git switch main
git pull
git switch -c feat/room-lobby
```

Branch names follow `<type>/<issue-number>`, naming the GitHub issue the branch answers (e.g. `feat/12`). A change with no issue falls back to `<type>/<short-kebab-description>`. The types:

| Prefix | Use for |
|---|---|
| `feat/` | New functionality |
| `fix/` | Bug fixes |
| `test/` | Tests or experiments |
| `docs/` | Documentation only |
| `refactor/` | Restructuring without behavior changes |
| `chore/` | Tooling, config, dependencies |
| `ci/` | CI pipelines |

Keep one logical change per branch. Put unrelated work on a separate branch.

### 2. Commit with Conventional Commits

Commit messages must follow [Conventional Commits](https://www.conventionalcommits.org/):

```
type(scope): short summary

Optional body explaining *why* the change was made.
```

Examples:

```
feat(room): add the room lobby
fix(game): keep the turn order stable when a player leaves
docs: explain how to run the server behind a reverse proxy
```

- Allowed types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`.
- Mark breaking changes with `!` (e.g. `feat!: change the message protocol`) or a `BREAKING CHANGE:` footer.
- The easiest way to get this right is `cz commit`, which asks you for each part. Plain `git commit` works too, as long as the message follows the format.

**Signed commits are encouraged.** Signing shows your commits as "Verified" on GitHub. The simplest way is with an SSH key:
1. Create a key: `ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519_github_signing`.
2. Add the `.pub` file on GitHub under Settings → SSH and GPG keys, with key type **Signing Key**.
3. Turn on signing in your clone:
   ```sh
   git config gpg.format ssh
   git config user.signingkey ~/.ssh/id_ed25519_github_signing.pub
   git config commit.gpgsign true
   ```

See [GitHub's guide](https://docs.github.com/en/authentication/managing-commit-signature-verification) for details.

### 3. Automatic checks

These run on every commit through pre-commit:

| Check | What it does |
|---|---|
| Commitizen | Rejects commit messages that don't follow the format |
| `gofmt` | Code must be formatted (`gofmt -w .` fixes it) |
| `go vet` | No vet findings allowed |
| gitleaks, private-key check | Blocks commits containing secrets |
| Large-file check | Blocks accidentally added large files |
| Whitespace / YAML / TOML | Basic hygiene |
| No commits to `main` | Forces the branch workflow |

Don't bypass the hooks with `--no-verify`. If a check fails, fix the cause.

Before opening a pull request, make sure these pass:

```sh
test -z "$(gofmt -l .)"
go vet ./...
go test ./...
```

**Tests:**
- A new feature comes with new tests for it.
- A bug fix comes with a regression test that fails without the fix.
- Don't change, skip or delete existing tests. If one fails, fix the code. If you think a test is wrong or a requirement has changed, say so in the pull request and let the owner decide.

### 4. Open a pull request

- Push your branch and open a pull request against `main`.
- The **PR title must also follow Conventional Commits**, e.g. `feat(game): add identity assignment`.
- CI checks every commit in the PR and the title. The PR can't be merged until it passes.
- CI also scans every commit in the PR for secrets with Gitleaks, the same scanner as the hook.
- Describe what changed and why, and how you tested it.
- **Only the project owner can merge pull requests into `main`.** The owner is the only one with write access. `main` is protected: it only accepts pull requests with signed commits and a passing CI check, and can't be force-pushed or deleted. The owner reviews your PR and merges it with a merge commit, so keep your commits clean and meaningful.
- Link the issue your PR answers with `Closes #<n>` in the description. The PR then gets the issue's labels automatically.

## Versioning and releases

The project uses [Semantic Versioning](https://semver.org/) (`vMAJOR.MINOR.PATCH`):

- **MAJOR:** breaking changes (e.g. a WebSocket protocol change existing clients must migrate to).
- **MINOR:** new features.
- **PATCH:** bug fixes.

While the version is `0.x`, breaking changes bump MINOR.

**Only the owner changes the project version, by hand, for now.** Keep `VERSION` and `version` in `.cz.toml` consistent. Agents and automation must leave the version unchanged and must not run `cz bump` or other automatic bump commands. Commitizen is used for commit messages and validation.

Agents may create an annotated, signed release tag only after the owner explicitly approves the exact tag and target commit, the manually set version matches, the tag is confirmed absent locally and remotely, and signing is available. If any prerequisite cannot be verified, leave the tag uncreated and report the blocker. Publishing the tag requires separate explicit approval. See `AGENTS.md` §4 for the complete rule.

## Code guidelines

- **Server only, with one exception:** clients live in their own repositories and talk to the server over WebSocket with JSON messages. The one exception is the bundled reference client in `web/`: a single static page (plain HTML, CSS and vanilla JavaScript, no build step), embedded with `go:embed` and served at `/`. Its only external resource is the optional Google Fonts stylesheet; the page works with system fonts without it. It stays a thin consumer of the protocol; richer clients still get their own repositories.
- **Server-authoritative:** all game state lives on the server. Clients send intents; the server validates and broadcasts. A client must never learn its own player's identity before the game reveals it.
- **Protocol discipline:** the message protocol is versioned and evolves through OpenSpec changes, not ad hoc edits.
- **Single executable:** any bundled game content is embedded with `go:embed`. Don't add runtime file dependencies, databases or external services.
- **Tests run anywhere:** test network behavior through `net/http/httptest` or in-memory connections, never by binding well-known ports.

## Licensing

This project is licensed under **GPL-3.0-or-later**. By submitting a contribution, you agree that it's licensed under the same terms.

- **Every source file starts with this header:**
  ```go
  // SPDX-License-Identifier: GPL-3.0-or-later
  // Copyright (C) 2026 PandaCubGames
  ```
  If you contribute a substantial new file, you may add your own copyright line below it.
- **Dependencies** must have a GPL-3.0-compatible license.
  - OK: MIT, Apache-2.0, BSD, ISC, Zlib, MPL-2.0, LGPL, GPL-3.0.
  - Not allowed: GPL-2.0-only, "non-commercial", proprietary or unlicensed modules.
- **Game content** (identity lists, category packs, clues) needs a redistributable, GPL-compatible license, such as CC0, CC BY or CC BY-SA 4.0. Add its source, license and attribution to [ATTRIBUTION.md](ATTRIBUTION.md) in the same pull request.
- **Never copy content from other games, quiz products or websites** without explicit permission. Content you write yourself is fine.

## Security and privacy

This repository is public. Never commit:
- secrets: API keys, tokens, passwords, private keys, TLS certificates, `.env` files,
- personal data, or paths from your machine.

The hooks scan for secrets, but you're responsible for what you commit. If you accidentally commit a secret, treat it as compromised and replace it. Deleting it in a later commit doesn't remove it from history.

## Using AI assistants

AI-assisted contributions are welcome. You're responsible for reviewing and understanding the code you submit. If an AI tool co-wrote a commit, credit it with a `Co-Authored-By:` trailer. Don't include links to private chat sessions in commit messages.

The repository is set up for both [Claude Code](https://claude.com/claude-code) and [Codex](https://openai.com/codex/):

- **Project rules** for agents are in [`AGENTS.md`](AGENTS.md). Codex reads it directly, and `CLAUDE.md` imports it for Claude Code. Put new rules in `AGENTS.md`.
- **OpenSpec skills** are in `.claude/skills/` (Claude Code) and `.agents/skills/` (Codex). They're generated by the OpenSpec CLI.
- **Every new spec is tracked as a GitHub issue.** When the owner approves a proposed OpenSpec change, an issue is opened for it before implementation starts, and the implementing PR closes it with `Closes #<n>`. See `AGENTS.md` for the details.
- **The owner's issues are triaged by a bot.** A Claude GitHub Action (`.github/workflows/issue-triage.yml`) reads each issue the owner opens (and the owner's answers on it), asks for anything an OpenSpec proposal would still need, and labels the issue `needs-info` (waiting on the reporter) or `spec-ready` (ready to become a proposal), and gives it a type label if it has none (`bug`, `enhancement`, `documentation` or `question`). It only comments and labels, and it ignores issues and comments from everyone but the owner. It signs in to the Claude API with Anthropic Workload Identity Federation, so no API key is stored anywhere: the owner configures the federation rule in the Claude Console and its IDs in the `ANTHROPIC_FEDERATION_RULE_ID`, `ANTHROPIC_ORGANIZATION_ID` and `ANTHROPIC_SERVICE_ACCOUNT_ID` Actions variables.
- **Work on an issue starts with a proposal.** An agent picking up an existing GitHub issue first creates an OpenSpec proposal that names the issue, and only implements after the owner approves it. `spec-ready` issues are the ones ready to pick up.
- **Subagents** (`spec-writer`, `spec-implementer`) are in `.claude/agents/` and `.codex/agents/`. If you change one, change both.
- **Hooks before the first commit.** An agent checks that `pre-commit` and Commitizen are installed and the hooks are enabled before it commits, installs them if they're missing, and never commits without them.
- **One commit per task.** An agent working through an OpenSpec change's `tasks.md` commits after every task: one atomic commit holding only that task's changes, with a Conventional Commit message. It still doesn't push without the owner's approval.
