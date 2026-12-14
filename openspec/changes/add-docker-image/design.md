# Design

## Context

See `proposal.md` — Why. The repository ships a static Go binary (`CGO_ENABLED=0`, AGENTS.md §0) and already runs three workflows under the §8 security rules: SHA-pinned third-party actions, minimal `permissions`, event data through `env:`. The owner's answers on issue #23: build on every commit to `main` (the repository has no develop branch), push to GitHub Container Registry, and the image carries the web page (#8) together with the server.

## Goals / Non-Goals

**Goals**
- Every commit on `main` yields `ghcr.io/pandacubgames/who-am-i:latest` (and `:<sha>`), already smoke-tested, so `docker run -p 8080:8080` serves `/ws` and `/healthz`.
- A superseded build stops when a newer commit lands.

**Non-Goals**
- The web page's content (#8) and release versioning (release images follow once the owner cuts tags, §4).
- arm64 images, image signing and SBOMs — follow-ups if wanted.
- Any change to the server itself.

## Decisions

1. **Plain `docker build` / `docker run` / `docker push` in `run:` steps, no third-party actions.** The ubuntu runner ships Docker; using it directly leaves nothing to SHA-pin beyond `actions/checkout`, which the repo already pins. Why not `docker/build-push-action`: it adds a third-party dependency for no capability this workflow needs.
2. **Multi-stage Dockerfile.** Stage one builds in the official `golang` image pinned to a digest, `CGO_ENABLED=0`, injecting the `VERSION` file's content into `server.Version` via `-ldflags "-X ..."` so `hello` reports the real version; stage two is `gcr.io/distroless/static` (digest-pinned): no shell, no package manager, just the binary, `EXPOSE 8080`, a non-root user, `ENTRYPOINT ["/whoami-server"]`.
3. **Smoke test before push.** The job runs the freshly built image, waits briefly, and curls `GET /healthz` on the mapped port; a failing container never reaches the registry. This is the lint-level verification a tooling change gets; the Go tests already gate the commit itself.
4. **Trigger `push` to `main`; concurrency group `docker-image` with `cancel-in-progress: true`** — the owner's "stop the current build and start the new one", one image per latest commit.
5. **Tags: `latest` and the full commit SHA.** `latest` is what the issue asks to run; the SHA tag makes any image traceable to its commit and lets a bad `latest` be rolled back by retagging.
6. **Auth: the job's `GITHUB_TOKEN` with `permissions: packages: write, contents: read`.** ghcr.io accepts it natively; no new secret, nothing stored. The resulting package is made public once by the owner in the package settings (a one-time manual step, noted in the tasks).
7. **The web page rides in the binary.** #8 plans the page as `go:embed`-ded static files served by the server, per §0's single-file rule. The image therefore never copies page files; rebuilding after #8 merges is enough. If #8 ends up choosing loose files instead, its change must update the Dockerfile — noted in both proposals.

## Risks / Trade-offs

- [`latest` moves on every commit to `main`] → that is what the issue asks for; the SHA tags keep every build addressable.
- [Digest-pinned base images go stale] → bumping the two digests is a normal `ci/` branch; Dependabot can be added later if wanted.
- [The smoke test adds ~seconds per build] → negligible against pushing a broken image.

## Migration Plan

Additive: merge, and the next commit to `main` publishes the first image. Rollback is deleting the workflow (existing images stay in the registry until the owner deletes them).

## Open Questions

1. **arm64:** release targets include Linux aarch64. Building it in CI needs QEMU (a third-party setup action) or a native runner; worth a follow-up issue?
2. **Release images:** should a version tag `vX.Y.Z` also push `ghcr.io/...:X.Y.Z`? That belongs with the release pipeline, owner's call later.
