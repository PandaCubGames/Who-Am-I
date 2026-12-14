# SPDX-License-Identifier: GPL-3.0-or-later
# Copyright (C) 2026 PandaCubGames

# Stage one builds the static whoami-server binary. It always runs on the
# build host's own architecture (--platform=$BUILDPLATFORM) and
# cross-compiles with GOOS/GOARCH, so an arm64 image needs no emulation:
# the final stage below never executes anything at build time.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS build
WORKDIR /src
COPY . .
ARG TARGETOS TARGETARCH
# CGO_ENABLED=0 keeps the binary static (AGENTS.md §0); the version baked
# into hello comes from the VERSION file, the project's source of truth.
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath \
    -ldflags "-s -w -X github.com/PandaCubGames/Who-Am-I/internal/server.Version=$(cat VERSION)" \
    -o /whoami-server ./cmd/whoami-server

# Stage two is the image that ships: no shell, no package manager, a
# non-root user, just the binary (the web page rides inside it, go:embed).
FROM gcr.io/distroless/static:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /whoami-server /whoami-server
EXPOSE 8080
ENTRYPOINT ["/whoami-server"]
