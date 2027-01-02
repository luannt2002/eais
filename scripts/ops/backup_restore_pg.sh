#!/usr/bin/env bash
set -euo pipefail

# Automated PostgreSQL backup & empty-DB restore rehearsal (Iceberg V01).
# Supports either direct pg_dump/psql on host or execution inside a Docker container (PG_DOCKER_CONTAINER).

SRC_DB="${EAIS_PG_DB:-eais}"
PG_USER="${EAIS_PG_SUPERUSER:-postgres}"
PG_HOST="${EAIS_PG_HOST:-127.0.0.1}"
PG_PORT="${EAIS_PG_PORT:-5432}"
BACKUP_DIR="${EAIS_BACKUP_DIR:-/tmp/eais_pg_backups}"
VERIFY_DB="${EAIS_RESTORE_VERIFY_DB:-eais_restore_verify}"
DOCKER_CONTAINER="${PG_DOCKER_CONTAINER:-}"
KEEP_VERIFY_DB="${KEEP_VERIFY_DB:-false}"

mkdir -p "$BACKUP_DIR"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
DUMP_FILE="${BACKUP_DIR}/${SRC_DB}_${STAMP}.sql"

run_psql() {
  local db="$1"
  shift
  if [[ -n "$DOCKER_CONTAINER" ]]; then
    docker exec -i "$DOCKER_CONTAINER" psql -U "$PG_USER" -d "$db" -v ON_ERROR_STOP=1 "$@"
  else
    psql -h "$PG_HOST" -p "$PG_PORT" -U "$PG_USER" -d "$db" -v ON_ERROR_STOP=1 "$@"
  fi
}

run_pg_dump() {
  if [[ -n "$DOCKER_CONTAINER" ]]; then
    docker exec "$DOCKER_CONTAINER" pg_dump -U "$PG_USER" --no-owner --no-privileges "$SRC_DB"
  else
    pg_dump -h "$PG_HOST" -p "$PG_PORT" -U "$PG_USER" --no-owner --no-privileges "$SRC_DB"
  fi
}

table_counts() {
  local db="$1"
  run_psql "$db" -At -c "
    SELECT table_name || ':' || (xpath('/row/cnt/text()', query_to_xml(format('SELECT count(*) AS cnt FROM public.%I', table_name), false, true, '')))[1]::text
    FROM information_schema.tables
    WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
    ORDER BY table_name;
  "
}

echo "==> [1/4] Dumping ${SRC_DB} -> ${DUMP_FILE}"
run_pg_dump > "$DUMP_FILE"
DUMP_BYTES="$(wc -c < "$DUMP_FILE")"
if [[ "$DUMP_BYTES" -lt 100 ]]; then
  echo "FAIL: dump file too small (${DUMP_BYTES} bytes)" >&2
  exit 1
fi

echo "==> [2/4] Recreating clean verify DB ${VERIFY_DB}"
run_psql postgres -c "DROP DATABASE IF EXISTS ${VERIFY_DB};" >/dev/null
run_psql postgres -c "CREATE DATABASE ${VERIFY_DB};" >/dev/null

echo "==> [3/4] Restoring ${DUMP_FILE} into ${VERIFY_DB}"
run_psql "$VERIFY_DB" < "$DUMP_FILE" >/dev/null

echo "==> [4/4] Verifying 100% table & row parity between ${SRC_DB} and ${VERIFY_DB}"
SRC_COUNTS="$(table_counts "$SRC_DB")"
DST_COUNTS="$(table_counts "$VERIFY_DB")"

if [[ "$SRC_COUNTS" != "$DST_COUNTS" ]]; then
  echo "FAIL: table/row mismatch after restore" >&2
  diff -u <(printf '%s\n' "$SRC_COUNTS") <(printf '%s\n' "$DST_COUNTS") || true
  exit 1
fi

TABLE_TOTAL="$(printf '%s\n' "$SRC_COUNTS" | grep -c ':' || true)"
if [[ "$KEEP_VERIFY_DB" != "true" ]]; then
  run_psql postgres -c "DROP DATABASE IF EXISTS ${VERIFY_DB};" >/dev/null
fi

printf '{"ok":true,"source_db":"%s","dump_file":"%s","dump_bytes":%s,"tables_verified":%s}\n' \
  "$SRC_DB" "$DUMP_FILE" "$DUMP_BYTES" "$TABLE_TOTAL"
