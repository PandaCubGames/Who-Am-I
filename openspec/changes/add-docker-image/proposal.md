# Proposal

> Answers #23. The issue already exists, so no new one is opened (AGENTS.md, "Work on an issue starts with a proposal"). Pure repo tooling — a Dockerfile and a workflow, no server behavior — so this change skips delta specs (`skip_specs: true`), like the issue-triage change.

## Why

Running the server today means building a Go binary yourself. Issue #23 asks for a Docker image built by CI, so a host with Docker runs the current `main` with one `docker run`. The owner's answers on the issue: build on every commit to `main`, push to GitHub Container Registry, and the image carries the web page (#8) together with the server.

## What Changes

- Add a `Dockerfile`: a multi-stage build that compiles the static `whoami-server` binary (`CGO_ENABLED=0`, version from the `VERSION` file via `-ldflags`) and copies it into a minimal final image that runs it on port 8080.
- Add `.github/workflows/docker-image.yml`: on every push to `main`, build the image for **both `linux/amd64` and `linux/arm64`** (the owner's answer on PR #24: arm64 belongs in this change, matching the Linux aarch64 release target), smoke-test the amd64 image (start the container, curl `GET /healthz`), and push the multi-arch manifest to `ghcr.io/pandacubgames/who-am-i` tagged `latest` and with the commit SHA. A new commit cancels a build still running (the owner's answer: stop the current build, start the new one).
- The web page (#8): the page is planned as static files embedded into the server binary with `go:embed` (AGENTS.md §0, single-file distribution), so the image carries and serves it automatically once #8 merges — this change needs no page-specific step and does not wait for #8.
- Document the image (README: how to run it; AGENTS.md §8: the new workflow; CHANGELOG).
- **Out of scope:** the web page itself (#8), release-tagged images (`ghcr.io/...:X.Y.Z` — the owner's answer on PR #24: that belongs to the release pipeline, created at a later date), and any registry other than ghcr.io.

## Capabilities

### New Capabilities

_None._ Repo tooling only; the server's behavior and protocol are untouched.

### Modified Capabilities

_None._

## Impact

- **Code:** no Go changes. New `Dockerfile`, new workflow, docs.
- **APIs:** none.
- **Dependencies:** none in the repository. The workflow logs in to ghcr.io with the job's own `GITHUB_TOKEN` (`packages: write`); no new secret.
- **Systems:** a public package `ghcr.io/pandacubgames/who-am-i` appears under the owner's account.
