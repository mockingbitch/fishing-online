# syntax=docker/dockerfile:1
#
# Build context is the REPOSITORY ROOT (see docker-compose.yml), because the
# server needs the game data from packages/game-data at runtime.

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY services/server/go.mod services/server/go.sum ./
RUN go mod download
COPY services/server/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# Static binary on a minimal base that runs as an unprivileged user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
COPY packages/game-data/data /game-data
ENV GAME_DATA_DIR=/game-data
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/server"]
