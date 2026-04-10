# Legal — Similar Cases Finder (MVP)

Go HTTP API under `services/api`, Vite + React web app under `web`. Product scope: `doc/HIGH_LEVEL_DESIGN.md`.

## Prerequisites

- Go 1.24+
- Node.js 20+ and npm
- PostgreSQL 16 (or use Docker Compose)

**First-time web setup:** from `web/`, run `npm install`. If install appears to hang with no output, it is often a **restricted network**. Run the same command in a normal terminal with full registry access.

## Configuration

| Variable | Required | Description |
|----------|----------|-------------|
| `DATABASE_URL` | **Yes** (API and ingest) | e.g. `postgres://legal:legal@localhost:5432/legal` |
| `OPENAI_API_KEY` | No | If unset, query expansion and result enrichment use deterministic fallbacks (dev/demo). |
| `OPENAI_MODEL` | No | Default `gpt-4o-mini`. |
| `PORT` | No | API listen port (default `8080`). |
| `ENV` | No | e.g. `development`. |
| `CORS_ALLOWED_ORIGINS` | No | Comma-separated list. Defaults include localhost dev and `:80` deploy. |

## Run with Docker Compose (recommended)

From the repo root:

```bash
docker compose -f docker-compose.dev.yaml up --build
```

- Web: `http://localhost:5173` (proxies `/v1` and `/health` to the API)
- API: `http://localhost:8080`
- Postgres: `localhost:5432` (user/db `legal`, password `legal` by default)

Set `OPENAI_API_KEY` in the environment or a `.env` file next to the compose file if you want full OpenAI-powered expansion and summaries.

## Run locally (without Compose)

**1. Postgres** — create database `legal` and user, then export `DATABASE_URL`.

**2. API**

```bash
make dev-api
# or: cd services/api && go run ./cmd/api
```

**3. Web**

```bash
make dev-web
# or: cd web && npm run dev
```

Open `http://localhost:5173`.

## Bulk ingest (CourtListener, Texas subset)

Place **one snapshot date** of these files in a directory (e.g. from [CourtListener bulk-data](https://storage.courtlistener.com/bulk-data/)):

- `courts-YYYY-MM-DD.csv.bz2`
- `dockets-YYYY-MM-DD.csv.bz2`
- `opinion-clusters-YYYY-MM-DD.csv.bz2`
- `opinions-YYYY-MM-DD.csv.bz2`

Ingest streams `.bz2` decompression and CSV rows **without loading the full files into memory**:

```bash
export DATABASE_URL='postgres://...'
go run ./cmd/ingest -data-dir /path/to/bulk/files
```

This truncates `corpus_opinions` and `match_results` and reloads the Texas-filtered corpus.

## API

| Method | Path | Notes |
|--------|------|--------|
| GET | `/health` | Liveness |
| POST | `/v1/matters` | Create matter (`state` must be `TX`; `issue_type`, `narrative`, `role`: `landlord` \| `tenant`) |
| GET | `/v1/matters/{matterID}` | Load matter |
| POST | `/v1/search` | Run FTS + rerank + OpenAI enrichment (`{ "matter_id": "uuid" }`) |

**Auth:** Phase 1 uses **anonymous matters** only (UUID per matter). No user accounts.

## Layout

```
services/api/     Go HTTP API (module: github.com/eysteinn/legal/api)
  cmd/api         HTTP server
  cmd/ingest      Streaming bulk ingest
web/              React + TypeScript + Vite
doc/              Design documents
```

## Tests

```bash
cd services/api && go test ./...
```
