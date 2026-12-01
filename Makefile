.PHONY: help dev down db server seed web test test-server test-web lint lint-server lint-web openapi build clean cf-check deploy-staging deploy-production

COMPOSE_DEV = docker compose -f docker-compose.yml -f docker-compose.dev.yml
DEV_DATABASE_URL ?= postgres://productexit:productexit@localhost:5432/productexit?sslmode=disable
TEST_DATABASE_URL ?= postgres://productexit:productexit@localhost:5432/productexit?sslmode=disable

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

test-server: ## Go tests (integration tests use TEST_DATABASE_URL)
	cd server && TEST_DATABASE_URL=$(TEST_DATABASE_URL) go test ./...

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

deploy-staging: ## Deploy staging to Cloudflare (needs MIGRATE_DATABASE_URL; docs/DEPLOYMENT.md)
	deploy/cloudflare/scripts/deploy.sh staging

deploy-production: ## Deploy production (also needs CONFIRM_PRODUCTION=yes)
	deploy/cloudflare/scripts/deploy.sh production

clean:
	rm -rf server/bin server/tmp clients/web/dist
