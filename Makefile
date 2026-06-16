.PHONY: deps clean lint test test-integration build start stop logs release \
        pdv gen-api run-api load \
        lint-db lint-api lint-ui lint-loader \
        test-db test-api test-api-integration test-ui test-loader test-loader-integration \
        coverage-api coverage-loader \
        build-api build-ui build-loader

BUILD_DIR := build
COMPOSE   := docker compose

# ---------------------------------------------------------------------------
# Top-level lifecycle (pure Docker; MongoDB runs as a local container)
# ---------------------------------------------------------------------------

# Prefetch the base images (MongoDB, mongo-express) and install the UI's
# node deps, which the host-side `lint-ui`/`test-ui` (tsc) need.
deps:
	$(COMPOSE) pull
	cd $(UI_DIR) && npm install --no-audit --no-fund

# Resets everything: stops/removes the local containers AND volumes (which
# wipes the MongoDB data + schema), then clears build/.
clean:
	-$(COMPOSE) --profile pdv down -v --remove-orphans
	rm -rf $(BUILD_DIR)
	mkdir -p $(BUILD_DIR)

lint: lint-db lint-api lint-ui lint-loader

test: test-api test-loader

test-integration: test-api-integration test-loader-integration

# Builds the API and UI Docker images. MongoDB is a stock image (pulled, not
# built); its schema is applied at startup by the mongo-init container.
build: build-api build-ui

# Starts the full local stack: MongoDB (+ schema init), API, and UI. Images are
# built on first run; use `make build` to rebuild after code changes.
start:
	$(COMPOSE) up -d
	@echo
	@echo "mongo        : mongodb://localhost:27017/?directConnection=true  (from host)"
	@echo "mongo-express: http://localhost:8081"
	@echo "api          : http://localhost:8080"
	@echo "ui           : http://localhost:5173"

stop:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f api ui

release:
	@echo "TODO: bump patch version, tag, push"

# ---------------------------------------------------------------------------
# Post-deployment verification (Playwright, against the local stack)
# ---------------------------------------------------------------------------
pdv:
	$(COMPOSE) run --rm --build pdv-test

# ---------------------------------------------------------------------------
# db (MongoDB schema / migrations)
# Schema lives in db/schema/setup.js, applied by the mongo-init container.
# ---------------------------------------------------------------------------
lint-db:
	find db/schema -name '*.js' -print0 | xargs -0 -n1 node --check
test-db:
	@echo "TODO: integration tests against ephemeral mongo container"

# ---------------------------------------------------------------------------
# api (Go; runs in a local Docker container via `make start`)
# ---------------------------------------------------------------------------
API_DIR := api

gen-api:
	cd $(API_DIR) && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen -config oapi-codegen.yaml openapi.yaml
lint-api:
	cd $(API_DIR) && go vet ./...
test-api:
	cd $(API_DIR) && go test ./...
test-api-integration:
	cd $(API_DIR) && go test -tags integration ./...
# Hand-written packages only — internal/api is generated (oapi-codegen) and
# its spec/error scaffolding would drag the number down misleadingly.
COVERPKG := github.com/sam-caldwell/mongo-bib/api/internal/auth,github.com/sam-caldwell/mongo-bib/api/internal/handler,github.com/sam-caldwell/mongo-bib/api/internal/store

coverage-api:
	mkdir -p $(BUILD_DIR)
	cd $(API_DIR) && go test -tags integration -coverpkg=$(COVERPKG) -coverprofile=../$(BUILD_DIR)/cover.out ./...
	cd $(API_DIR) && go tool cover -func=../$(BUILD_DIR)/cover.out | tail -20
build-api:
	$(COMPOSE) build api
# Host-run server for fast iteration (connects to the local Mongo on :27017).
run-api:
	cd $(API_DIR) && AUTH_MODE=dev go run ./cmd/server

# ---------------------------------------------------------------------------
# ui (SpecifyJS SPA; runs in a local Docker container via `make start`)
# ---------------------------------------------------------------------------
UI_DIR := ui

lint-ui:
	cd $(UI_DIR) && (test -d node_modules || npm install --no-audit --no-fund) && npm run lint
# No dedicated UI unit suite yet; the typecheck is the gate. The browser-level
# smoke test lives in pdv/tests/ui.spec.ts (run via `make pdv`).
test-ui:
	cd $(UI_DIR) && (test -d node_modules || npm install --no-audit --no-fund) && npm run lint
build-ui:
	$(COMPOSE) build ui

# ---------------------------------------------------------------------------
# loader (legacy bibliography -> mongo-bib, into the local Mongo)
# ---------------------------------------------------------------------------
LOADER_DIR := loader

# Clones github.com/sam-caldwell/bibliography and loads it into the local Mongo
# (requires `make start` first). Override with LOADER_ARGS, e.g.
# `make load LOADER_ARGS=--dry-run` or `make load LOADER_ARGS="--source /tmp/biblegacy"`.
load:
	cd $(LOADER_DIR) && go run . $(LOADER_ARGS)
lint-loader:
	cd $(LOADER_DIR) && go vet ./...
test-loader:
	cd $(LOADER_DIR) && go test ./...
test-loader-integration:
	cd $(LOADER_DIR) && go test -tags integration ./...
LOADER_COVERPKG := github.com/sam-caldwell/mongo-bib/loader/internal/bibtex,github.com/sam-caldwell/mongo-bib/loader/internal/loader
coverage-loader:
	mkdir -p $(BUILD_DIR)
	cd $(LOADER_DIR) && go test -tags integration -coverpkg=$(LOADER_COVERPKG) -coverprofile=../$(BUILD_DIR)/cover-loader.out ./...
	cd $(LOADER_DIR) && go tool cover -func=../$(BUILD_DIR)/cover-loader.out | tail -20
build-loader:
	mkdir -p $(BUILD_DIR)
	cd $(LOADER_DIR) && go build -o ../$(BUILD_DIR)/loader .
