# Proposal

> Tracking issue: to be opened on the owner's approval of this change (AGENTS.md, "Every new spec is tracked as a GitHub issue").

## Why

The project's rules make every GitHub issue the seed of an OpenSpec proposal, but nothing checks that an issue actually carries what a proposal needs: a sparse issue ("add rooms pls") forces the spec-writer to guess or stalls on questions nobody asked at filing time. Triage by Claude at the moment an issue is created turns each issue into spec-ready input while the reporter is still around to answer.

## What Changes

- Add a GitHub Actions workflow that runs Claude (`anthropics/claude-code-action`) when an issue is opened and when a reporter answers on it, to talk the issue through:
  - check the issue against what a future OpenSpec proposal needs — the problem and why it matters, the desired behavior, scope boundaries, acceptance criteria, and WebSocket-protocol/compatibility impact;
  - ask the reporter the missing questions as issue comments, and re-check when they answer;
  - label the outcome: `needs-info` while information is missing, `spec-ready` once a spec-writer could start `/opsx:propose` from the issue alone.
- Create the two triage labels in the repository.
- Document the triage flow and labels in `AGENTS.md` (and the `CONTRIBUTING.md` summary): `spec-ready` is the signal that an issue can become a proposal.
- Repo tooling only: no server code, no spec-level behavior change (`skip_specs: true`).

## Capabilities

### New Capabilities

_None — this change is repository tooling; it adds no behavior to the game server. The change declares `skip_specs: true`._

### Modified Capabilities

_None._

## Impact

- **Code:** a new workflow in `.github/workflows/` (no change under `cmd/` or `internal/`).
- **Dependencies:** the pinned `anthropics/claude-code-action` GitHub Action; no Go dependency.
- **Secrets:** the workflow needs an Anthropic credential in the repository's Actions secrets, added by the owner by hand; only the secret's name appears in the repository (AGENTS.md §6).
- **Systems:** GitHub issues gain two labels and bot comments; the triage bot follows the repository's workflow-security rules (SHA-pinned actions, minimal permissions, event data via `env:`).
- **Cost:** each issue-triage run spends Anthropic API tokens; the design bounds when the workflow fires.
