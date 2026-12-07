# Entry points for the whole repository. See CLAUDE.md for details.

SERVER_DIR := services/server

# Development database from docker-compose.yml. Override by exporting DATABASE_URL.
export DATABASE_URL ?= postgres://ufj:ufj_dev_password@127.0.0.1:5433/ufj?sslmode=disable

# Accounts (Phase 4), development values. The key signs session cookies: a
# real deployment sets its own secret of at least 32 bytes. The cookie is not
# Secure because the dev server is plain HTTP, and the login/registration
# limits are raised so local testing (many tabs and probe accounts from
# 127.0.0.1) does not trip them. Never use these values outside your machine.
export AUTH_TOKEN_KEY ?= dev-only-session-key-never-use-in-production-0123
export AUTH_COOKIE_SECURE ?= 0
export AUTH_LOGIN_PAIR_MAX ?= 1000
export AUTH_LOGIN_IP_MAX ?= 10000
export AUTH_LOGIN_ACCOUNT_SLOW_AFTER ?= 1000
export AUTH_REGISTER_PER_HOUR ?= 1000
export AUTH_REGISTER_ATTEMPTS_PER_HOUR ?= 10000
export AUTH_IP_RATE_PER_SECOND ?= 1000
export AUTH_IP_BURST ?= 10000

.PHONY: help install db-up db-down server server-short-day web test lint build check smoke

help:
	@echo "make install   - install JS workspace dependencies"
	@echo "make db-up     - start PostgreSQL in Docker"
	@echo "make db-down   - stop PostgreSQL"
	@echo "make server    - run the Go server (needs db-up)"
	@echo "make server-short-day - the Go server on the short-day fixture (120 s day, 40 s weather slots)"
	@echo "make web       - run the web client dev server"
	@echo "make test      - run all tests (Go with -race, JS); needs db-up for the PostgreSQL tests"
	@echo "make lint      - go vet + eslint + typecheck"
	@echo "make build     - build the server binary and the web client"
	@echo "make check     - lint, test and build"
	@echo "make smoke     - open the client in headless Chrome (needs make web; required at a phase gate)"

install:
	npm install

db-up:
	docker compose up -d db

db-down:
	docker compose down

server:
	cd $(SERVER_DIR) && go run ./cmd/server

# The same server on test data: packages/game-data/fixtures/short-day.patch.json
# applied to the real data in a new temporary directory, given as GAME_DATA_DIR.
# There is no switch in the server; the fixture passes the same validation.
# Listens on SERVER_ADDR like make server.
server-short-day:
	@dir=$$(mktemp -d) && node packages/game-data/make-fixture.mjs short-day $$dir && cd $(SERVER_DIR) && GAME_DATA_DIR=$$dir go run ./cmd/server

web:
	npm run dev:web

# The fish AI measurement targets skip themselves under -race (too slow there to
# judge a target); the second line runs them. The third runs the full-loop
# measurement of Phase 5 (time to the first trophy), which skips itself the same way.
test:
	cd $(SERVER_DIR) && go test -race -count=1 ./...
	cd $(SERVER_DIR) && go test -count=1 ./internal/fish -run TestMeasurements
	cd $(SERVER_DIR) && go test -count=1 ./internal/session -run TestJourneyMeasure
	npm run test

lint:
	cd $(SERVER_DIR) && go vet ./...
	npm run lint
	npm run typecheck

build:
	cd $(SERVER_DIR) && go build -o bin/server ./cmd/server
	npm run build

check: lint test build

# Not part of check: needs Chrome and a running dev server. Covers engine
# lifecycle, which the unit tests cannot reach without a GPU.
smoke:
	npm run smoke -w @ufj/web-game
