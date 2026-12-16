# syntax=docker/dockerfile:1
#
# Build context is the REPOSITORY ROOT (see docker-compose.yml), because the
# server needs the game data from packages/game-data at runtime.

# Base images are pinned by digest (security review N5), so a rebuild gets
# the same bytes. Pinned 2026-12-16. To update: docker pull <image>, then
#   docker image inspect --format '{{index .RepoDigests 0}}' <image>
# and rebuild and test the image before committing the new digest.
FROM golang:1.27-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS build
WORKDIR /src
COPY services/server/go.mod services/server/go.sum ./
RUN go mod download
COPY services/server/ ./
# Build info reported by GET /api/v1/version and the startup log.
ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /out/server ./cmd/server

# Static binary on a minimal base that runs as an unprivileged user.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/server /server
COPY packages/game-data/data /game-data
ENV GAME_DATA_DIR=/game-data
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/server"]
