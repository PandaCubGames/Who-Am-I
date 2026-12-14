# Tasks

Per AGENTS.md §5: one task, one commit, hooks passing, each commit stands on its own. This change is repo tooling (`skip_specs: true`); there is no Go code to test, so verification is lint-level plus the workflow's own smoke test.

## 1. Image

- [ ] 1.1 Add the `Dockerfile`: a digest-pinned `golang` build stage (`CGO_ENABLED=0`, `-ldflags "-X .../internal/server.Version=$(cat VERSION)"`) and a digest-pinned `gcr.io/distroless/static` final stage running `/whoami-server` as non-root with `EXPOSE 8080`. Verify locally as far as the environment allows: `docker build` and a `curl /healthz` smoke run where Docker exists, otherwise at least `CGO_ENABLED=0 go build` of the same command and a hadolint-style read-through; record what was verified in the commit message.

## 2. Workflow

- [ ] 2.1 Add `.github/workflows/docker-image.yml`: trigger `push` to `main`; concurrency group `docker-image` with `cancel-in-progress: true`; `permissions: contents: read, packages: write`; steps: checkout (SHA-pinned), register binfmt for arm64 with a digest-pinned `docker run --privileged tonistiigi/binfmt` (no setup action), `docker buildx create`, build the amd64 image locally and smoke-test it (run the container, curl `GET /healthz`, fail otherwise), `docker login ghcr.io` with the job's `GITHUB_TOKEN`, then `docker buildx build --platform linux/amd64,linux/arm64 --push` tagged `ghcr.io/pandacubgames/who-am-i:latest` and `:<sha>` (the owner's answer on PR #24: arm64 ships in this change). No third-party actions beyond the pinned checkout; nothing interpolates event data into `run:`. Verify the `check-yaml` hook passes and the workflow matches AGENTS.md §8 line by line.

## 3. Documentation

- [ ] 3.1 Document the image: README gains a "Run with Docker" snippet (`docker run -p 8080:8080 ghcr.io/pandacubgames/who-am-i:latest`); AGENTS.md §8 describes `docker-image.yml` next to the other workflows (and CONTRIBUTING.md stays consistent); CHANGELOG.md records the change. Hooks pass.

## Workflow follow-up

- Issue #23 already exists; the implementing PR body says `Closes #23`.
- After the first image is pushed, the owner makes the `who-am-i` package public in the GitHub package settings (one-time).
- After merge: watch the first `docker-image` run on `main`, then `docker run` the published image as the live check.
- Archive the change with `/opsx:archive` after the owner merges the PR.
