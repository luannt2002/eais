#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ENV_FILE="${ROOT_DIR}/.env.live"
FE_ENV_FILE="${ROOT_DIR}/ui/web/.env.local"
DRY_RUN=0
PRINT_CREDS=0
ADMIN_USER="${SSO_SEED_ADMIN_USER:-admin@eais.local}"
ADMIN_SUB="${SSO_SEED_ADMIN_SUB:-u-admin-01}"
ADMIN_TENANT="${SSO_SEED_ADMIN_TENANT:-}"

usage() {
  cat <<'EOF'
Usage: ./scripts/dev/init-auth.sh [options]

Initialize or synchronize local Enterprise SSO & Seed Admin credentials in .env.live
(gitignored, chmod 600) so both EAIS backend (:8080) and SSO portal (:4174) share the
same signing key, issuer, and admin account without hardcoding secrets in git.

Options:
  --env-file PATH     Target env file (default: .env.live)
  --user EMAIL        Seed admin username (default: admin@eais.local)
  --sub ID            Seed admin JWT subject (default: u-admin-01)
  --tenant ID         Optional default tenant_id claim
  --dry-run           Show planned actions without writing files or touching DB
  --print-creds       Print configured seed username/password after initialization
  -h, --help          Show this help
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --env-file) ENV_FILE="$2"; shift 2 ;;
    --user) ADMIN_USER="$2"; shift 2 ;;
    --sub) ADMIN_SUB="$2"; shift 2 ;;
    --tenant) ADMIN_TENANT="$2"; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    --print-creds) PRINT_CREDS=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 2 ;;
  esac
done

rand_hex() {
  local bytes="${1:-32}"
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex "$bytes"
  else
    head -c "$bytes" /dev/urandom | od -An -tx1 | tr -d ' \n'
  fi
}

get_env_val() {
  local key="$1"
  [[ -f "$ENV_FILE" ]] || return 0
  local line
  line="$(grep -E "^${key}=" "$ENV_FILE" 2>/dev/null | tail -n 1 || true)"
  printf '%s' "$line" | cut -d= -f2- | sed 's/^"//; s/"$//'
}

ensure_env_key() {
  local key="$1"
  local val="$2"
  local existing
  existing="$(get_env_val "$key")"
  if [[ -n "$existing" ]]; then
    return 0
  fi
  if [[ "$DRY_RUN" -eq 1 ]]; then
    echo "[dry-run] would append ${key}=*** to ${ENV_FILE}"
    return 0
  fi
  printf '%s=%s\n' "$key" "$val" >> "$ENV_FILE"
}

if [[ "$DRY_RUN" -eq 0 ]]; then
  touch "$ENV_FILE"
  chmod 600 "$ENV_FILE"
fi

SIGNING_KEY="$(get_env_val EAIS_SSO_SIGNING_KEY)"
if [[ -z "$SIGNING_KEY" ]]; then
  SIGNING_KEY="$(get_env_val SSO_SIGNING_KEY)"
fi
if [[ -z "$SIGNING_KEY" ]]; then
  SIGNING_KEY="$(rand_hex 32)"
fi

ISSUER="$(get_env_val EAIS_SSO_ISSUER)"
if [[ -z "$ISSUER" ]]; then
  ISSUER="http://127.0.0.1:4174"
fi

SEED_PASS="$(get_env_val SSO_SEED_ADMIN_PASSWORD)"
if [[ -z "$SEED_PASS" ]]; then
  SEED_PASS="Eais@$(rand_hex 8)"
fi

ensure_env_key "EAIS_SSO_ISSUER" "$ISSUER"
ensure_env_key "EAIS_SSO_SIGNING_KEY" "$SIGNING_KEY"
ensure_env_key "SSO_LISTEN" "127.0.0.1:4174"
ensure_env_key "SSO_ISSUER" "$ISSUER"
ensure_env_key "SSO_SIGNING_KEY" "$SIGNING_KEY"
ensure_env_key "SSO_ALLOWED_ORIGINS" "http://localhost:5173,http://127.0.0.1:5173"
ensure_env_key "SSO_SEED_ADMIN_USER" "$ADMIN_USER"
ensure_env_key "SSO_SEED_ADMIN_PASSWORD" "$SEED_PASS"
ensure_env_key "SSO_SEED_ADMIN_SUB" "$ADMIN_SUB"
if [[ -n "$ADMIN_TENANT" ]]; then
  ensure_env_key "SSO_SEED_ADMIN_TENANT" "$ADMIN_TENANT"
fi

if [[ ! -f "$FE_ENV_FILE" ]] || ! grep -q '^VITE_SSO_PORTAL_URL=' "$FE_ENV_FILE"; then
  if [[ "$DRY_RUN" -eq 1 ]]; then
    echo "[dry-run] would set VITE_SSO_PORTAL_URL=${ISSUER} in ${FE_ENV_FILE}"
  else
    printf 'VITE_SSO_PORTAL_URL=%s\n' "$ISSUER" >> "$FE_ENV_FILE"
  fi
fi

PG_ADMIN_DSN="$(get_env_val EAIS_PG_ADMIN_DSN)"
if [[ -z "$PG_ADMIN_DSN" ]]; then
  PG_ADMIN_DSN="${EAIS_PG_ADMIN_DSN:-}"
fi
PG_DSN="$(get_env_val EAIS_PG_DSN)"
if [[ -z "$PG_DSN" ]]; then
  PG_DSN="${EAIS_PG_DSN:-}"
fi
SEED_DSN="${PG_ADMIN_DSN:-$PG_DSN}"

FINAL_USER="$(get_env_val SSO_SEED_ADMIN_USER)"
FINAL_SUB="$(get_env_val SSO_SEED_ADMIN_SUB)"
FINAL_TENANT="$(get_env_val SSO_SEED_ADMIN_TENANT)"
FINAL_PASS="$(get_env_val SSO_SEED_ADMIN_PASSWORD)"

if [[ -n "$SEED_DSN" ]] && command -v psql >/dev/null 2>&1; then
  if [[ "$DRY_RUN" -eq 1 ]]; then
    echo "[dry-run] would seed active admin membership (sub=${FINAL_SUB}) in PostgreSQL"
  else
    if [[ -n "$FINAL_TENANT" ]]; then
      psql "$SEED_DSN" -v ON_ERROR_STOP=1 -v tenant_id="$FINAL_TENANT" -v sso_sub="$FINAL_SUB" <<'SQL' >/dev/null 2>&1 || true
INSERT INTO eais_tenant_members (tenant_id, workspace_id, sso_sub, roles, entity_scope, status)
VALUES (:'tenant_id', 'default', :'sso_sub', '["admin","approver","auditor","director"]'::jsonb, '*', 'active')
ON CONFLICT (tenant_id, sso_sub) DO UPDATE
SET roles = EXCLUDED.roles, entity_scope = EXCLUDED.entity_scope, status = 'active';
SQL
    else
      psql "$SEED_DSN" -v ON_ERROR_STOP=1 -v sso_sub="$FINAL_SUB" <<'SQL' >/dev/null 2>&1 || true
INSERT INTO eais_tenant_members (tenant_id, workspace_id, sso_sub, roles, entity_scope, status)
SELECT tenant_id, 'default', :'sso_sub', '["admin","approver","auditor","director"]'::jsonb, '*', 'active'
FROM eais_tenants
WHERE status = 'active'
ON CONFLICT (tenant_id, sso_sub) DO UPDATE
SET roles = EXCLUDED.roles, entity_scope = EXCLUDED.entity_scope, status = 'active';
SQL
    fi
  fi
fi

echo "OK: Auth environment ready in ${ENV_FILE} (chmod 600, gitignored)."
echo "  - SSO Portal Issuer : ${ISSUER}"
echo "  - Seed Admin User   : ${FINAL_USER:-$ADMIN_USER} (sub=${FINAL_SUB:-$ADMIN_SUB})"
if [[ "$PRINT_CREDS" -eq 1 && "$DRY_RUN" -eq 0 ]]; then
  echo "  - Seed Admin Pass   : ${FINAL_PASS}"
fi
echo ""
echo "Next steps:"
echo "  1) set -a && source ${ENV_FILE} && set +a"
echo "  2) go run ./tools/sso-portal"
echo "  3) go run ./cmd/eais serve --addr 127.0.0.1:8080"
