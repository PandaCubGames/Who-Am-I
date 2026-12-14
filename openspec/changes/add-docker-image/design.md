# Design

## Context

See `proposal.md` — Why. The repository ships a static Go binary (`CGO_ENABLED=0`, AGENTS.md §0) and already runs three workflows under the §8 security rules: SHA-pinned third-party actions, minimal `permissions`, event data through `env:`. The owner's answers on issue #23: build on every commit to `main` (the repository has no develop branch), push to GitHub Container Registry, and the image carries the web page (#8) together with the server.

## Goals / Non-Goals

**Goals**
- Every commit on `main` yields `ghcr.io/pandacubgames/who-am-i:latest` (and `:<sha>`), already smoke-tested, so `docker run -p 8080:8080` serves `/ws` and `/healthz`.
- A superseded build stops when a newer commit lands.

**Goals (continued)**
- The image is multi-arch: `linux/amd64` and `linux/arm64`, matching the Linux release targets (the owner's answer on PR #24).

**Non-Goals**
- The web page's content (#8) and release versioning (release images follow with the release pipeline, created at a later date — the owner's answer on PR #24).
- Image signing and SBOMs — follow-ups if wanted.
- Any change to the server itself.

## Decisions

1. **Plain `docker buildx` / `docker run` in `run:` steps, no third-party actions.** The ubuntu runner ships Docker with buildx; using it directly leaves nothing to SHA-pin beyond `actions/checkout`, which the repo already pins. Why not `docker/build-push-action` or `docker/setup-qemu-action`: they add third-party dependencies for no capability the runner's own tools lack — arm64 emulation comes from registering binfmt handlers with one digest-pinned `docker run --privileged tonistiigi/binfmt` step, the documented buildx way, not from an action.
2. **Multi-stage Dockerfile.** Stage one builds in the official `golang` image pinned to a digest, `CGO_ENABLED=0`, injecting the `VERSION` file's content into `server.Version` via `-ldflags "-X ..."` so `hello` reports the real version; stage two is `gcr.io/distroless/static` (digest-pinned): no shell, no package manager, just the binary, `EXPOSE 8080`, a non-root user, `ENTRYPOINT ["/whoami-server"]`.
3. **Smoke test before push.** The job builds the amd64 image locally, runs it, waits briefly, and curls `GET /healthz` on the mapped port; a failing container never reaches the registry. The arm64 half runs under emulation only to build, not to serve the smoke test — Go cross-builds deterministically, so testing one architecture's runtime wiring covers the Dockerfile. The Go tests already gate the commit itself.
   3a. **Multi-arch via `docker buildx build --platform linux/amd64,linux/arm64 --push`.** One builder (`docker buildx create`), binfmt registered per decision 1, one manifest list per tag so `docker run` picks the right architecture on either host.
4. **Trigger `push` to `main`; concurrency group `docker-image` with `cancel-in-progress: true`** — the owner's "stop the current build and start the new one", one image per latest commit.
5. **Tags: `latest` and the full commit SHA.** `latest` is what the issue asks to run; the SHA tag makes any image traceable to its commit and lets a bad `latest` be rolled back by retagging.
6. **Auth: the job's `GITHUB_TOKEN` with `permissions: packages: write, contents: read`.** ghcr.io accepts it natively; no new secret, nothing stored. The resulting package is made public once by the owner in the package settings (a one-time manual step, noted in the tasks).
7. **The web page rides in the binary.** #8 plans the page as `go:embed`-ded static files served by the server, per §0's single-file rule. The image therefore never copies page files; rebuilding after #8 merges is enough. If #8 ends up choosing loose files instead, its change must update the Dockerfile — noted in both proposals.

## Risks / Trade-offs

- [`latest` moves on every commit to `main`] → that is what the issue asks for; the SHA tags keep every build addressable.
- [Digest-pinned base images go stale] → bumping the two digests is a normal `ci/` branch; Dependabot can be added later if wanted.
- [The smoke test adds ~seconds per build] → negligible against pushing a broken image.
- [The arm64 build runs under QEMU emulation and is slower] → the binary is a small static Go build; minutes, not hours, and `cancel-in-progress` keeps only the newest commit building.

## Migration Plan

Additive: merge, and the next commit to `main` publishes the first image. Rollback is deleting the workflow (existing images stay in the registry until the owner deletes them).

## Open Questions

_None — both were answered by the owner on PR #24:_

1. **arm64:** in scope on this branch (no follow-up issue); built with buildx and binfmt emulation, no third-party action — see decisions 1 and 3a.
2. **Release images:** no `ghcr.io/...:X.Y.Z` tags here; the release pipeline will be created at a later date.
