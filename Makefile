# Entry points for the whole repository. See CLAUDE.md for details.

SERVER_DIR := services/server

# Development database from docker-compose.yml. Override by exporting DATABASE_URL.
export DATABASE_URL ?= postgres://ufj:ufj_dev_password@127.0.0.1:5433/ufj?sslmode=disable

# Development-only server settings (accounts since Phase 4, abuse limits since
# Phase 7). The key signs session cookies and is PUBLIC: a real deployment sets
# its own secret of at least 32 bytes. The cookie is not Secure because the dev
# server is plain HTTP, and the login, registration, handshake and per-account
# limits are raised so local testing (many tabs and probe accounts from
# 127.0.0.1) does not trip them. AUTH_ALLOW_DEV_KEY=1 is the only way the
# server accepts the public key. The dev server listens on loopback only
# (127.0.0.1:8080; the Vite proxy's http://localhost:8080 reaches it).
#
# These are given on the command line of the server targets only (server,
# server-short-day, server-fixture), never exported to the rest of the
# Makefile, so no other target and no deployment inherits them (security
# review S4). Each can still be overridden from the environment; an empty
# value (e.g. from a sourced .env) counts as unset.
SERVER_ADDR := $(or $(strip $(SERVER_ADDR)),127.0.0.1:8080)
AUTH_TOKEN_KEY := $(or $(strip $(AUTH_TOKEN_KEY)),dev-only-session-key-never-use-in-production-0123)
AUTH_COOKIE_SECURE := $(or $(strip $(AUTH_COOKIE_SECURE)),0)
AUTH_LOGIN_PAIR_MAX := $(or $(strip $(AUTH_LOGIN_PAIR_MAX)),1000)
AUTH_LOGIN_IP_MAX := $(or $(strip $(AUTH_LOGIN_IP_MAX)),10000)
AUTH_LOGIN_ACCOUNT_SLOW_AFTER := $(or $(strip $(AUTH_LOGIN_ACCOUNT_SLOW_AFTER)),1000)
AUTH_REGISTER_PER_HOUR := $(or $(strip $(AUTH_REGISTER_PER_HOUR)),1000)
AUTH_REGISTER_ATTEMPTS_PER_HOUR := $(or $(strip $(AUTH_REGISTER_ATTEMPTS_PER_HOUR)),10000)
AUTH_IP_RATE_PER_SECOND := $(or $(strip $(AUTH_IP_RATE_PER_SECOND)),1000)
AUTH_IP_BURST := $(or $(strip $(AUTH_IP_BURST)),10000)
AUTH_ACCOUNT_RATE_PER_SECOND := $(or $(strip $(AUTH_ACCOUNT_RATE_PER_SECOND)),1000)
AUTH_ACCOUNT_BURST := $(or $(strip $(AUTH_ACCOUNT_BURST)),10000)
WS_HANDSHAKE_IP_RATE_PER_SECOND := $(or $(strip $(WS_HANDSHAKE_IP_RATE_PER_SECOND)),1000)
WS_HANDSHAKE_IP_BURST := $(or $(strip $(WS_HANDSHAKE_IP_BURST)),10000)
WS_HANDSHAKE_ACCOUNT_RATE_PER_SECOND := $(or $(strip $(WS_HANDSHAKE_ACCOUNT_RATE_PER_SECOND)),1000)
WS_HANDSHAKE_ACCOUNT_BURST := $(or $(strip $(WS_HANDSHAKE_ACCOUNT_BURST)),10000)
DEV_SERVER_ENV = SERVER_ADDR='$(SERVER_ADDR)' AUTH_TOKEN_KEY='$(AUTH_TOKEN_KEY)' AUTH_COOKIE_SECURE='$(AUTH_COOKIE_SECURE)' AUTH_ALLOW_DEV_KEY=1 \
	AUTH_LOGIN_PAIR_MAX='$(AUTH_LOGIN_PAIR_MAX)' AUTH_LOGIN_IP_MAX='$(AUTH_LOGIN_IP_MAX)' \
	AUTH_LOGIN_ACCOUNT_SLOW_AFTER='$(AUTH_LOGIN_ACCOUNT_SLOW_AFTER)' AUTH_REGISTER_PER_HOUR='$(AUTH_REGISTER_PER_HOUR)' \
	AUTH_REGISTER_ATTEMPTS_PER_HOUR='$(AUTH_REGISTER_ATTEMPTS_PER_HOUR)' AUTH_IP_RATE_PER_SECOND='$(AUTH_IP_RATE_PER_SECOND)' \
	AUTH_IP_BURST='$(AUTH_IP_BURST)' AUTH_ACCOUNT_RATE_PER_SECOND='$(AUTH_ACCOUNT_RATE_PER_SECOND)' \
	AUTH_ACCOUNT_BURST='$(AUTH_ACCOUNT_BURST)' WS_HANDSHAKE_IP_RATE_PER_SECOND='$(WS_HANDSHAKE_IP_RATE_PER_SECOND)' \
	WS_HANDSHAKE_IP_BURST='$(WS_HANDSHAKE_IP_BURST)' WS_HANDSHAKE_ACCOUNT_RATE_PER_SECOND='$(WS_HANDSHAKE_ACCOUNT_RATE_PER_SECOND)' \
	WS_HANDSHAKE_ACCOUNT_BURST='$(WS_HANDSHAKE_ACCOUNT_BURST)'

# Build info of the server binary (GET /api/v1/version, startup log). A release
# build sets VERSION; COMMIT defaults to the checked-out revision ("-dirty" with
# uncommitted changes). The image takes the same two as build args, e.g.
#   docker compose --profile full build --build-arg VERSION=1.0.0 \
#     --build-arg COMMIT=$(git describe --always --dirty --abbrev=12 --exclude='*')
VERSION ?= 0.0.0-dev
COMMIT ?= $(shell git describe --always --dirty --abbrev=12 --exclude='*' 2>/dev/null || echo unknown)
SERVER_LDFLAGS = -X main.version=$(VERSION) -X main.commit=$(COMMIT)
# The dev targets (server, server-short-day, server-fixture) stamp the same
# build info, and the VCS revision Go reads at run time (go run leaves it out
# unless asked), so /api/v1/version and the playtest record
# (PLAYTEST_RECORD_DIR) name the code that ran.
SERVER_RUN_FLAGS = -buildvcs=true -ldflags '$(SERVER_LDFLAGS)'

.PHONY: help install db-up db-down server server-short-day server-fixture web test lint build check smoke measure

help:
	@echo "make install   - install JS workspace dependencies"
	@echo "make db-up     - start PostgreSQL in Docker"
	@echo "make db-down   - stop PostgreSQL"
	@echo "make server    - run the Go server (needs db-up)"
	@echo "make server-short-day - the Go server on the short-day fixture (120 s day, 40 s weather slots)"
	@echo "make server-fixture FIXTURE=a[,b] - the Go server on game-data fixtures, on its own database ufj_fixture"
	@echo "make web       - run the web client dev server"
	@echo "make test      - run all tests (Go with -race, JS); needs db-up for the PostgreSQL tests"
	@echo "make lint      - go vet + eslint + typecheck"
	@echo "make build     - build the server binary and the web client"
	@echo "make check     - lint, test and build"
	@echo "make measure   - Phase 6 balance gates outside test (D3, D4/D5, R13b full, snakehead; ~15 min; before a phase gate)"
	@echo "make smoke     - open the client in headless Chrome (needs make web; required at a phase gate)"

install:
	npm install

db-up:
	docker compose up -d db

db-down:
	docker compose down

server:
	cd $(SERVER_DIR) && $(DEV_SERVER_ENV) go run $(SERVER_RUN_FLAGS) ./cmd/server

# Fixture data is written to a fixed directory under .cache/ (git-ignored),
# so a client can be built with the very same bytes: the server refuses a
# join whose game data hash differs from its own
# (docs/design/phase-7-game-data-version.md). Run the alternative Vite with
# the UFJ_GAME_DATA_DIR printed on start. make-fixture.mjs marks the directory
# with fixture.json; the server refuses marked data unless
# GAME_DATA_ALLOW_FIXTURE=1, which is set here on the command line of these two
# targets only, never exported for the whole Makefile.
FIXTURE_DATA_ROOT := $(CURDIR)/.cache/game-data

# The same server on test data: packages/game-data/fixtures/short-day.patch.json
# applied to the real data in .cache/game-data/short-day, given as GAME_DATA_DIR.
# The fixture passes the same validation as the real data. Listens on
# SERVER_ADDR like make server.
server-short-day:
	@dir='$(FIXTURE_DATA_ROOT)/short-day' && node packages/game-data/make-fixture.mjs short-day "$$dir" \
		&& echo "client for this server: UFJ_GAME_DATA_DIR=$$dir" \
		&& cd $(SERVER_DIR) && $(DEV_SERVER_ENV) GAME_DATA_ALLOW_FIXTURE=1 GAME_DATA_DIR="$$dir" go run $(SERVER_RUN_FLAGS) ./cmd/server

# The server on any fixtures of packages/game-data/fixtures, applied in order:
#   make server-fixture FIXTURE=snakehead-lake
#   SERVER_ADDR=127.0.0.1:18096 make server-fixture FIXTURE=snakehead-lake,ten-minute-day
# It uses its own database, FIXTURE_DATABASE (ufj_fixture on the same PostgreSQL
# as db-up, created if missing; the server migrates it on start), never the dev
# database: a fixture can change what a catch means (the snakehead-lake fixture
# puts a fourth species into the real lake id), and catches and stamps such as
# first_snakehead are permanent. Not for -short-day (that one changes only the
# clock, so it keeps the dev database).
FIXTURE_DB_NAME ?= ufj_fixture
FIXTURE_DATABASE ?= postgres://ufj:ufj_dev_password@127.0.0.1:5433/$(FIXTURE_DB_NAME)?sslmode=disable
server-fixture:
	@test -n "$(FIXTURE)" || { echo "usage: make server-fixture FIXTURE=<name>[,<name>...]"; exit 2; }
	@docker compose exec -T db psql -U ufj -d ufj -tAc "SELECT 1 FROM pg_database WHERE datname = '$(FIXTURE_DB_NAME)'" | grep -q 1 \
		|| docker compose exec -T db createdb -U ufj $(FIXTURE_DB_NAME)
	@dir='$(FIXTURE_DATA_ROOT)/$(FIXTURE)' && node packages/game-data/make-fixture.mjs '$(FIXTURE)' "$$dir" \
		&& echo "client for this server: UFJ_GAME_DATA_DIR=$$dir" \
		&& cd $(SERVER_DIR) && $(DEV_SERVER_ENV) DATABASE_URL='$(FIXTURE_DATABASE)' GAME_DATA_ALLOW_FIXTURE=1 GAME_DATA_DIR="$$dir" go run $(SERVER_RUN_FLAGS) ./cmd/server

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
	cd $(SERVER_DIR) && go build -ldflags '$(SERVER_LDFLAGS)' -o bin/server ./cmd/server
	npm run build

check: lint test build

# Balance gates of Phase 6 that are too slow for test (about 15 minutes in all;
# docs/content/backlog.md, "Bộ đo hồi quy cân bằng"). Run before a phase gate and
# after any change that moves the fish AI's random draws. Not included, hours
# each: TestCrowdMeasure, TestBaitMeasure, contrast-shots.
measure:
	cd $(SERVER_DIR) && go test -count=1 ./internal/fish -run 'TestPeriodTrack|TestRecastAroundPeriodChange'
	cd $(SERVER_DIR) && go test -count=1 -timeout 30m ./internal/session -run TestJourneyD3 -journey.d3seeds=100
	cd $(SERVER_DIR) && go test -count=1 ./internal/fishing -run TestFishOnWaterChannelR13b -fishing.r13b.full
	cd $(SERVER_DIR) && go test -count=1 ./internal/fish -run TestMeasurements -data.fixture=snakehead-lake
	cd $(SERVER_DIR) && go test -count=1 ./internal/fish -run TestSnakeheadMeasurements -data.fixture=snakehead-lake
	cd $(SERVER_DIR) && go test -count=1 -timeout 90m ./internal/session -run TestJourneySnakeheadGates -journey.snakehead=400

# Not part of check: needs Chrome and a running dev server. Covers engine
# lifecycle, which the unit tests cannot reach without a GPU.
smoke:
	npm run smoke -w @ufj/web-game
