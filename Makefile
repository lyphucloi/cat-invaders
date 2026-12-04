GO ?= go
DOCKER_COMPOSE ?= docker compose

.PHONY: help
help:
	@echo "Cat Invaders development commands:"
	@echo ""
	@echo "  make db-up       Start PostgreSQL"
	@echo "  make db-down     Stop PostgreSQL"
	@echo "  make db-logs     Show PostgreSQL logs"
	@echo "  make db-shell    Open PostgreSQL shell"
	@echo "  make migrate     Apply pending migrations"
	@echo "  make api         Start Game API locally"
	@echo "  make test        Run Game API tests"
	@echo "  make dev         Start PostgreSQL, migrate, and Game API"

# --------------------------------------------------
# Database
# --------------------------------------------------

.PHONY: db-up
db-up:
	$(DOCKER_COMPOSE) up -d postgres

.PHONY: db-down
db-down:
	$(DOCKER_COMPOSE) stop postgres

.PHONY: db-logs
db-logs:
	$(DOCKER_COMPOSE) logs -f postgres

.PHONY: db-shell
db-shell:
	$(DOCKER_COMPOSE) exec postgres psql -U catinvaders -d catinvaders

# --------------------------------------------------
# Database migrations
# --------------------------------------------------

.PHONY: migrate
migrate:
	$(DOCKER_COMPOSE) run --rm migrate

# --------------------------------------------------
# Game API
# --------------------------------------------------

.PHONY: api
api:
	$(GO) run ./services/game-api/cmd/api

.PHONY: test
test:
	$(GO) test ./services/game-api/...

# --------------------------------------------------
# Development
# --------------------------------------------------

.PHONY: dev
dev:
	$(MAKE) db-up
	$(MAKE) migrate
	$(MAKE) api

# ==========================================
# Protobuf / Buf
# ==========================================

.PHONY: proto-deps
proto-deps:
	buf dep update

.PHONY: proto-lint
proto-lint:
	buf lint

.PHONY: proto-generate
proto-generate:
	buf generate

.PHONY: proto-breaking
proto-breaking:
	buf breaking --against '.git#branch=main'

.PHONY: proto
proto: proto-lint proto-generate

.PHONY: game-server
game-server:
	@echo Starting local Game Server...
	powershell -NoProfile -Command "$$env:AGONES_ENABLED='false'; $$env:GAME_SERVER_PORT='7777'; go run ./services/game-server/cmd/server"