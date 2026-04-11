#!/usr/bin/env bash
# Apply plain SQL files under migrations/sql (sorted by filename) using the dev Compose Postgres (db).
# Records schema_migrations — same as the API — so ./migrate.sh and API startup stay in sync.
#
# From repo root:  ./migrate.sh
# Env: COMPOSE_FILE, MIGRATIONS_DIR, POSTGRES_USER, POSTGRES_DB, POSTGRES_PASSWORD (see .env)

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT"

if [ -f .env ]; then
  set -a
  # shellcheck source=/dev/null
  . ./.env
  set +a
fi

COMPOSE_FILE="${COMPOSE_FILE:-docker-compose.dev.yaml}"
MIGRATIONS_DIR="${MIGRATIONS_DIR:-$ROOT/migrations/sql}"

POSTGRES_USER="${POSTGRES_USER:-legal}"
POSTGRES_DB="${POSTGRES_DB:-legal}"
POSTGRES_PASSWORD="${POSTGRES_PASSWORD:-legal}"

if docker compose version >/dev/null 2>&1; then
  DC=(docker compose)
elif command -v docker-compose >/dev/null 2>&1; then
  DC=(docker-compose)
else
  echo "Error: need docker compose."
  exit 1
fi

if [ ! -d "$MIGRATIONS_DIR" ]; then
  echo "Error: migrations directory not found: $MIGRATIONS_DIR"
  exit 1
fi

shopt -s nullglob
FILES=("$MIGRATIONS_DIR"/*.sql)
if [ "${#FILES[@]}" -eq 0 ]; then
  echo "No .sql files in $MIGRATIONS_DIR"
  exit 0
fi
readarray -t FILES < <(printf '%s\n' "${FILES[@]}" | LC_ALL=C sort)

psql_base() {
  "${DC[@]}" -f "$COMPOSE_FILE" exec -T \
    -e "PGPASSWORD=${POSTGRES_PASSWORD}" \
    db psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 "$@"
}

psql_scalar() {
  psql_base -tAc "$1" | tr -d '[:space:]'
}

sql_escape() {
  printf '%s' "$1" | sed "s/'/''/g"
}

echo "Ensuring schema_migrations table exists..."
psql_base -c "
CREATE TABLE IF NOT EXISTS schema_migrations (
  version TEXT PRIMARY KEY,
  applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
"

for f in "${FILES[@]}"; do
  name="$(basename "$f")"
  esc="$(sql_escape "$name")"
  already="$(psql_scalar "SELECT COUNT(*) FROM schema_migrations WHERE version = '${esc}'")"
  if [ "$already" = "1" ]; then
    echo "skip (already applied): $name"
    continue
  fi
  echo "apply: $name"
  psql_base < "$f"
  psql_base -c "INSERT INTO schema_migrations (version) VALUES ('${esc}');"
  echo "  ok: $name"
done

echo "Done."
