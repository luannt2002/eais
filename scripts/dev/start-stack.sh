#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ENV_FILE="${ROOT_DIR}/.env.live"
RUN_DIR="/tmp/eais-stack"
ACTION="start"
DRY_RUN=0
PRINT_CREDS=0
SKIP_BUILD=0

usage() {
  cat <<'EOF'
Usage: ./scripts/dev/start-stack.sh [start|stop|restart|status] [options]

Manage the local EAIS full stack (SSO Portal :4174, EAIS Backend :8080, Web Console :5173)
as detached OS daemons backed by .env.live (auto-initialized via scripts/dev/init-auth.sh).

Commands:
  start          Initialize auth env if needed, build binaries, and start all 3 services (default)
  stop           Stop all running stack daemons tracked in /tmp/eais-stack
  restart        Stop then start all services
  status         Check HTTP healthz status and PIDs for all 3 services

Options:
  --env-file PATH   Env file to source (default: .env.live)
  --skip-build      Skip rebuilding /tmp/eais-live and /tmp/sso-portal-live
  --print-creds     Display the seeded SSO username and password from .env.live
  --dry-run         Print planned commands without modifying processes or files
  -h, --help        Show this help
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    start|stop|restart|status) ACTION="$1"; shift ;;
    --env-file) ENV_FILE="$2"; shift 2 ;;
    --skip-build) SKIP_BUILD=1; shift ;;
    --print-creds) PRINT_CREDS=1; shift ;;
    --dry-run) DRY_RUN=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown argument: $1" >&2; usage >&2; exit 2 ;;
  esac
done

mkdir -p "$RUN_DIR"

http_code() {
  local code
  code="$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 "$1" 2>/dev/null || true)"
  echo "${code:-000}"
}

wait_http() {
  local name="$1"
  local url="$2"
  local retries="${3:-20}"
  for ((i=1; i<=retries; i++)); do
    local code
    code="$(http_code "$url")"
    if [[ "$code" == "200" || "$code" == "304" ]]; then
      echo "  [OK] ${name} (${url}) -> HTTP ${code}"
      return 0
    fi
    sleep 0.5
  done
  echo "  [WARN] ${name} (${url}) did not become ready (HTTP $(http_code "$url")). Check log in ${RUN_DIR}/"
  return 1
}

stop_service() {
  local name="$1"
  local pid_file="${RUN_DIR}/${name}.pid"
  if [[ -f "$pid_file" ]]; then
    local pid
    pid="$(cat "$pid_file" 2>/dev/null || true)"
    if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
      if [[ "$DRY_RUN" -eq 1 ]]; then
        echo "[dry-run] would stop ${name} (pid ${pid})"
      else
        kill "$pid" 2>/dev/null || true
        sleep 0.3
        kill -9 "$pid" 2>/dev/null || true
        echo "  [STOPPED] ${name} (pid ${pid})"
      fi
    fi
    [[ "$DRY_RUN" -eq 0 ]] && rm -f "$pid_file"
  fi
}

do_stop() {
  echo "==> Stopping EAIS local stack..."
  stop_service "eais-backend"
  stop_service "sso-portal"
  stop_service "ui-web"
  if [[ "$DRY_RUN" -eq 0 ]]; then
    pkill -f '/tmp/sso-portal-live' 2>/dev/null || true
    pkill -f '/tmp/eais-live serve' 2>/dev/null || true
  fi
}

do_status() {
  echo "==> EAIS Local Stack Status"
  printf '  %-16s %-32s HTTP %s\n' "SSO Portal" "http://127.0.0.1:4174/healthz" "$(http_code http://127.0.0.1:4174/healthz)"
  printf '  %-16s %-32s HTTP %s\n' "EAIS Backend" "http://127.0.0.1:8080/healthz" "$(http_code http://127.0.0.1:8080/healthz)"
  printf '  %-16s %-32s HTTP %s\n' "Web Console" "http://127.0.0.1:5173" "$(http_code http://127.0.0.1:5173)"
}

do_start() {
  echo "==> [1/4] Syncing SSO & Seed Admin environment (${ENV_FILE})..."
  local init_flags=(--env-file "$ENV_FILE")
  [[ "$DRY_RUN" -eq 1 ]] && init_flags+=(--dry-run)
  [[ "$PRINT_CREDS" -eq 1 ]] && init_flags+=(--print-creds)
  "${ROOT_DIR}/scripts/dev/init-auth.sh" "${init_flags[@]}"

  if [[ "$DRY_RUN" -eq 1 ]]; then
    echo "[dry-run] would source ${ENV_FILE}, build /tmp/sso-portal-live & /tmp/eais-live, and start 3 daemons."
    return 0
  fi

  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a

  if [[ "$SKIP_BUILD" -eq 0 ]]; then
    echo "==> [2/4] Building Go binaries (/tmp/sso-portal-live, /tmp/eais-live)..."
    (cd "$ROOT_DIR" && go build -o /tmp/sso-portal-live ./tools/sso-portal)
    (cd "$ROOT_DIR" && go build -o /tmp/eais-live ./cmd/eais)
  fi

  echo "==> [3/4] Starting detached services..."
  stop_service "sso-portal"
  pkill -f '/tmp/sso-portal-live' 2>/dev/null || true
  setsid /tmp/sso-portal-live >"${RUN_DIR}/sso-portal.log" 2>&1 < /dev/null &
  echo $! > "${RUN_DIR}/sso-portal.pid"
  wait_http "SSO Portal" "http://127.0.0.1:4174/healthz" 20 || true

  if [[ -n "${EAIS_PG_DSN:-}" ]]; then
    stop_service "eais-backend"
    pkill -f '/tmp/eais-live serve' 2>/dev/null || true
    setsid /tmp/eais-live serve -addr "${EAIS_LISTEN:-127.0.0.1:8080}" >"${RUN_DIR}/eais-backend.log" 2>&1 < /dev/null &
    echo $! > "${RUN_DIR}/eais-backend.pid"
    wait_http "EAIS Backend" "http://127.0.0.1:8080/healthz" 30 || true
  else
    echo "  [SKIP] EAIS Backend (:8080): EAIS_PG_DSN is not set in ${ENV_FILE}."
    echo "         Add EAIS_PG_DSN=postgres://... to ${ENV_FILE} and run: ./scripts/dev/start-stack.sh restart"
  fi

  if [[ "$(http_code http://127.0.0.1:5173)" == "200" ]]; then
    echo "  [OK] Web Console (http://127.0.0.1:5173) already running"
  else
    setsid bash -c "cd '${ROOT_DIR}/ui/web' && bun run dev -- --host 127.0.0.1 --port 5173" >"${RUN_DIR}/ui-web.log" 2>&1 < /dev/null &
    echo $! > "${RUN_DIR}/ui-web.pid"
    wait_http "Web Console" "http://127.0.0.1:5173" 30 || true
  fi

  echo "==> [4/4] Stack ready"
  do_status
  echo ""
  echo "Login URL : http://localhost:5173/login"
  echo "Seed User : ${SSO_SEED_ADMIN_USER:-admin@eais.local} (sub=${SSO_SEED_ADMIN_SUB:-u-admin-01})"
  echo "Logs      : ${RUN_DIR}/{sso-portal,eais-backend,ui-web}.log"
}

case "$ACTION" in
  start) do_start ;;
  stop) do_stop ;;
  restart) do_stop; do_start ;;
  status) do_status ;;
esac
