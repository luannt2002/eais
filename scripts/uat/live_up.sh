#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
ENV_FILE="${ENV_FILE:-.env.live}"
[ -f "$ENV_FILE" ] || ENV_FILE=".env"
[ -f "$ENV_FILE" ] || { echo "Missing .env.live or .env (copy .env.example and set API keys)"; exit 1; }
mkdir -p .uat
[ -f .uat/kek.env ] || echo "EAIS_BYOK_KEK=$(python3 -c 'import secrets;print(secrets.token_hex(32))')" > .uat/kek.env
chmod 600 .uat/kek.env
go build -o .uat/eais ./cmd/eais
pkill -f ".uat/eais serve" || true
sleep 1
set -a; source "$ENV_FILE"; source .uat/kek.env; set +a
export EAIS_DISTRIBUTED_RATELIMIT="${EAIS_DISTRIBUTED_RATELIMIT:-true}"
setsid nohup .uat/eais serve -addr 127.0.0.1:8080 > .uat/eais.log 2>&1 < /dev/null &
for _ in $(seq 1 30); do curl -fs 127.0.0.1:8080/healthz >/dev/null && break; sleep 1; done
python3 scripts/uat/seed.py --restart-sso "$@"
curl -fs 127.0.0.1:5173/ >/dev/null || echo "WARN: web console :5173 is down (cd ui/web && bun run dev --host 127.0.0.1 --port 5173)"
echo "live stack ready"
