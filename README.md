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
## Database migrations

Plain SQL lives in **`migrations/sql/`** at the repo root. The **API does not run migrations** — apply them yourself before starting the server:

```bash
# With dev Compose Postgres running:
./migrate.sh
```

This streams each `*.sql` file (sorted by name) into `psql` inside the `db` container and tracks applied files in **`schema_migrations`**.

- **`00001_initial.sql`** — `matters`, `corpus_opinions` (with FTS), `match_results`
- **`00002_corpus_snapshot_columns.sql`** — `source_snapshot`, `ingested_at` on `corpus_opinions` (for merge ingests)
- **`00003_three_state_corpus.sql`** — matters may use `TX`/`FL`/`CA`; `corpus_opinions.us_state` for search scoping

`corpus_opinions` starts **empty** after migrate; load data with **bulk ingest** (`cmd/ingest`). By default ingest **merges**: it **upserts** rows by CourtListener opinion id (adds new rows and refreshes overlapping ones) and sets `source_snapshot` / `ingested_at` from the run. The corpus is filtered to **Texas, Florida, and California** courts (`us_state` on each row). Use **`--replace-all`** to **truncate** `corpus_opinions` and `match_results` first when you want a full reload of that snapshot only.

Retrieval uses **tiered Postgres FTS** (strict websearch first, then OR-style keyword rewriting, issue type, a broad landlord–tenant OR query, then `plainto`) so long plain-English narratives still hit indexed rows instead of over-constraining with implicit AND on every token.

## Run with Docker Compose (recommended)

From the repo root:

```bash
docker compose -f docker-compose.dev.yaml up --build
```

- Web: `http://localhost:5173` (proxies `/v1` and `/health` to the API)
- API: `http://localhost:8080`
- Postgres: `localhost:5432` (user/db `legal`, password `legal` by default)

Copy **`.env.example`** to **`.env`** in the repo root (Compose reads it for `POSTGRES_PASSWORD` and optional `OPENAI_*`). There is nothing on plain `http://localhost/` in the **dev** setup (no port **80**). For **`docker-compose.deploy.yaml`**, the built UI is on **`http://localhost:80`**; the API is only reachable inside the Compose network there (nginx proxies `/v1` and `/health`).

If `:8080` or `:5173` refuses connections, check `docker compose -f docker-compose.dev.yaml ps` and `docker compose ... logs api`: the API waits for Postgres and retries DNS for the `db` host on startup.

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

## Bulk ingest (CourtListener, TX / FL / CA subset)

Place **one snapshot date** of these files in a directory (e.g. from [CourtListener bulk-data](https://storage.courtlistener.com/bulk-data/)):

- `courts-YYYY-MM-DD.csv.bz2`
- `dockets-YYYY-MM-DD.csv.bz2`
- `opinion-clusters-YYYY-MM-DD.csv.bz2`
- `opinions-YYYY-MM-DD.csv.bz2`

Ingest streams `.bz2` decompression and CSV rows **without loading the full files into memory**. Progress is logged to **stderr** (phase start, periodic row/batch counts, final totals and elapsed time).

```bash
export DATABASE_URL='postgres://...'
go run ./cmd/ingest -data-dir /path/to/bulk/files
# Full replace (truncate then load):
# go run ./cmd/ingest -data-dir /path/to/bulk/files -replace-all
```

Default behavior **merges** into the corpus (upsert by opinion id). Pass **`-replace-all`** to truncate `corpus_opinions` and `match_results` and reload the TX/FL/CA-filtered subset from the files in `-data-dir`.

## API

| Method | Path | Notes |
|--------|------|--------|
| GET | `/health` | Liveness |
| POST | `/v1/matters` | Create matter (`state` must be `TX`, `FL`, or `CA`; `issue_type`, `narrative`, `role`: `landlord` \| `tenant`) |
| GET | `/v1/matters/{matterID}` | Load matter |
| POST | `/v1/search` | Run FTS + rerank + OpenAI enrichment (`{ "matter_id": "uuid" }`) |
| GET | `/v1/matters/{matterID}/matches` | Persisted matches + corpus fields (for reloading results without re-running search) |
| GET | `/v1/opinions/{opinionID}` | One opinion by numeric id (case detail in the web app) |

**Auth:** Phase 1 uses **anonymous matters** only (UUID per matter). No user accounts.

**Web app:** React Router routes `/`, `/describe`, `/matter/:id/results`, `/matter/:id/case/:opinionId`. Saved matters and full-result snapshots live in **browser localStorage** only.

## Layout

```
services/api/     Go HTTP API (module: github.com/eysteinn/legal/api)
  cmd/api         HTTP server
  cmd/ingest      Streaming bulk ingest
migrations/sql/   Postgres schema SQL (apply with `./migrate.sh`, not by the API)
web/              React + TypeScript + Vite
doc/              Design documents
```

## Tests

```bash
cd services/api && go test ./...
```
