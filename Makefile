.PHONY: help dev down db server seed web test test-server test-web lint lint-server lint-web openapi build clean cf-check deploy-staging deploy-production

COMPOSE_DEV = docker compose -f docker-compose.yml -f docker-compose.dev.yml
DEV_DATABASE_URL ?= postgres://productexit:productexit@localhost:5432/productexit?sslmode=disable
# Empty by default: test-server then makes a throwaway database (see below).
TEST_DATABASE_URL ?=

help: ## Show targets
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-18s %s\n", $$1, $$2}'

# --renew-anon-volumes: the web container's node_modules is an anonymous volume;
# without it, npm dependencies added since the last run never reach the container.
dev: ## Run the full stack in Docker with hot reload (seeds demo data)
	$(COMPOSE_DEV) up --build --renew-anon-volumes

down: ## Stop the Docker stack
	$(COMPOSE_DEV) down

db: ## Start only Postgres
	docker compose up -d postgres

server: ## Run the API locally (needs server/.env)
	cd server && set -a && . ./.env && set +a && go run ./cmd/server

seed: ## Re-apply demo data to the dev database (make dev does this automatically)
	cd server && DATABASE_URL=$(DEV_DATABASE_URL) APP_ENV=development DEMO_PASSWORD=$${DEMO_PASSWORD:-productexit-demo} go run ./cmd/seed

web: ## Run the Vite dev server locally
	cd clients/web && npm install && npm run dev

test: test-server test-web ## Run all tests

# Integration tests insert visible data and mutate seeded rows, so by default they
# run in a throwaway database (<dev name>_test, made on the compose Postgres from
# `make db`) that is removed afterwards, even when tests fail.
#   TEST_DATABASE_URL=...  use this database as given (CI); none is created or removed
#   KEEP_TEST_DB=1         keep the throwaway database after the run
#   ALLOW_DEV_DB=1         allow a target database named "productexit" (the dev database)
test-server: ## Go tests in a throwaway database (see TEST_DATABASE_URL, KEEP_TEST_DB, ALLOW_DEV_DB)
	@set -e; \
	if [ -n "$(TEST_DATABASE_URL)" ]; then \
		url='$(TEST_DATABASE_URL)'; created=0; \
	else \
		url=$$(echo '$(DEV_DATABASE_URL)' | sed -E 's#^(.*/)([^/?]+)(\?.*)?$$#\1\2_test\3#'); created=1; \
	fi; \
	name=$$(echo "$$url" | sed -E 's#^.*/([^/?]+)(\?.*)?$$#\1#'); \
	if [ "$$name" = "productexit" ] && [ "$$ALLOW_DEV_DB" != "1" ]; then \
		echo "refusing to run tests against the dev database 'productexit' (set ALLOW_DEV_DB=1 to override)" >&2; exit 1; \
	fi; \
	psql_admin() { docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U productexit -d postgres -c "$$1"; }; \
	if [ "$$created" = "1" ]; then \
		if ! echo "$$name" | grep -Eq '^[a-z0-9_]+$$' || [ "$$name" = "postgres" ]; then echo "bad test database name '$$name'" >&2; exit 1; fi; \
		cleanup() { if [ "$$KEEP_TEST_DB" = "1" ]; then echo "kept test database $$name"; else psql_admin "DROP DATABASE IF EXISTS $$name WITH (FORCE)" >/dev/null || true; fi; }; \
		trap cleanup EXIT INT TERM; \
		psql_admin "DROP DATABASE IF EXISTS $$name WITH (FORCE)" >/dev/null; \
		psql_admin "CREATE DATABASE $$name" >/dev/null; \
	fi; \
	cd server && TEST_DATABASE_URL="$$url" go test ./...

test-web: ## Web tests
	cd clients/web && npm test

lint: lint-server lint-web ## Run all linters

lint-server:
	cd server && go vet ./... && golangci-lint run ./...

lint-web:
	cd clients/web && npm run lint && npm run typecheck

openapi: ## Regenerate web API types from server/api/openapi.yaml
	cd clients/web && npm run openapi:types

build: ## Build API binary and web bundle
	cd server && go build -o bin/server ./cmd/server
	cd clients/web && npm run build

cf-check: ## Check the Cloudflare Worker: types, tests, shell scripts
	cd deploy/cloudflare && npm ci && npm run typecheck && npm test
	shellcheck deploy/cloudflare/scripts/*.sh server/cloudflare/entrypoint.sh

deploy-staging: ## Deploy staging to Cloudflare (needs MIGRATE_DATABASE_URL; docs/DEPLOYMENT-cloudflare.md)
	deploy/cloudflare/scripts/deploy.sh staging

deploy-production: ## Deploy production (also needs CONFIRM_PRODUCTION=yes)
	deploy/cloudflare/scripts/deploy.sh production

# Everything a fresh clone wouldn't have: the Docker stack with its volumes
# (database, Go module cache) and the images it built, plus every git-ignored
# file (node_modules, builds, uploads, test output). Kept: env/secret files and
# local agent settings, which a clone can't recreate, and untracked files that
# aren't ignored (uncommitted work).
CLEAN_KEEP = -e '!.env' -e '!.env.*' -e '!.dev.vars' -e '!.dev.vars.*' -e '!.secrets*' \
	-e '!.claude/' -e '!.claude/**' -e '!.superpowers/' -e '!.superpowers/**'

clean: ## Reset to a fresh clone: Docker containers, volumes (DB) and images, and all git-ignored files except secrets
	$(COMPOSE_DEV) down --volumes --remove-orphans --rmi local
	git clean -fdX $(CLEAN_KEEP)
