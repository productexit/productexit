# Product Exit

A marketplace where software engineers build products, grow them to pre-revenue or post-revenue, and **sell them**. Buyers review verified metrics, make offers, pay through escrow, and receive a guided handover of every asset.

**Stack:** Go API (chi, pgx, JWT) · React 19 SPA (Vite, TypeScript, Tailwind v4, TanStack Query, Zod) · PostgreSQL 16 · Docker Compose.

See [docs/TECH_STACK.md](docs/TECH_STACK.md) for the architecture, domain model, and roadmap.

## Quick start

```bash
make dev       # applies migrations and loads demo data automatically
```

- Web: http://localhost:5173 (the marketplace is the home page; no account needed to browse)
  - Log in as **priya@productexit.invalid** for the Studio (`/studio`) and offer review, or **marcus@productexit.invalid** for the ShipLog deal room (`/deals`). Password: `productexit-demo` (override with `DEMO_PASSWORD`).
  - `make seed` re-applies the demo data on demand.
- API: http://localhost:8080 (`/health`, `/api/openapi.yaml`, `/api/v1/listings`)

### Without Docker for the app

```bash
make db                                  # Postgres only
cp server/.env.example server/.env
make server                              # API on :8080 (applies migrations)
make web                                 # Vite on :5173 (proxies /api to :8080)
```

## Common commands

| Command | What it does |
|---------|--------------|
| `make test` | Go tests (with Postgres integration tests) + web tests |
| `make lint` | `go vet`, golangci-lint, ESLint, `tsc` |
| `make openapi` | Regenerate web types from `server/api/openapi.yaml` |
| `make build` | Build the API binary and the web bundle |

## Layout

```
server/        Go API (cmd/server, internal/*, migrations/, api/openapi.yaml)
clients/web/   React SPA
docs/          Architecture and design docs
```
