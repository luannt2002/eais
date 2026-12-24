#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT_DIR"

LAN_IP="${EAIS_LAN_IP:-10.0.1.16}"
SSO_PORT="${EAIS_SSO_PORT:-4174}"
API_PORT="${EAIS_API_PORT:-8080}"
UI_PORT="${EAIS_UI_PORT:-5173}"
TENANT="${EAIS_DEV_TENANT:-enterprise-prod}"
ADMIN_EMAIL="${EAIS_DEV_ADMIN_EMAIL:-admin@eais.local}"
ADMIN_PASS="${EAIS_DEV_ADMIN_PASS:-Eais@9ad5fb54b3cb4dc7}"
LOG_DIR="${EAIS_LOG_DIR:-/tmp/eais-lan-logs}"

mkdir -p "$LOG_DIR"

usage() {
  echo "Usage: $0 {start|stop|restart|status|token|rebuild}"
  exit 1
}

mint_token() {
  python3 - "$LAN_IP" "$SSO_PORT" "$UI_PORT" "$ADMIN_EMAIL" "$ADMIN_PASS" <<'PY'
import sys, json, urllib.request, urllib.parse, urllib.error, base64, hashlib, secrets
ip, sso_port, ui_port, email, password = sys.argv[1:6]
sso = f"http://{ip}:{sso_port}"
redirect = f"http://{ip}:{ui_port}/auth/callback"
v = secrets.token_urlsafe(32)
c = base64.urlsafe_b64encode(hashlib.sha256(v.encode()).digest()).rstrip(b"=").decode()
form = urllib.parse.urlencode({
    "client_id": "eais-web", "redirect_uri": redirect,
    "code_challenge": c, "code_challenge_method": "S256", "state": "lan-script",
    "username": email, "password": password,
}).encode()
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl): return None
try:
    urllib.request.build_opener(NoRedirect).open(
        urllib.request.Request(f"{sso}/authorize", data=form, method="POST",
                               headers={"Content-Type": "application/x-www-form-urlencoded"}),
        timeout=15,
    )
except urllib.error.HTTPError as e:
    loc = e.headers.get("Location", "")
    code = urllib.parse.parse_qs(urllib.parse.urlparse(loc).query).get("code", [""])[0]
    if not code:
        raise SystemExit(f"SSO authorize failed: HTTP {e.code} loc={loc}")
tok_resp = urllib.request.urlopen(urllib.request.Request(
    f"{sso}/token",
    data=urllib.parse.urlencode({
        "grant_type": "authorization_code", "code": code, "client_id": "eais-web",
        "redirect_uri": redirect, "code_verifier": v,
    }).encode(),
    method="POST",
    headers={"Content-Type": "application/x-www-form-urlencoded"},
), timeout=15).read()
print(json.loads(tok_resp)["access_token"])
PY
}

rebuild_bins() {
  echo "==> Building /tmp/eais-live and /tmp/sso-portal-live ..."
  go build -o /tmp/eais-live.new ./cmd/eais && mv /tmp/eais-live.new /tmp/eais-live
  go build -o /tmp/sso-portal-live.new ./tools/sso-portal && mv /tmp/sso-portal-live.new /tmp/sso-portal-live
}

stop_stack() {
  echo "==> Stopping LAN services on $LAN_IP ..."
  pkill -f "/tmp/eais-live serve" 2>/dev/null || true
  pkill -f "/tmp/sso-portal-live" 2>/dev/null || true
  pkill -f "vite.*--host $LAN_IP" 2>/dev/null || true
  sleep 1
}

start_stack() {
  [[ -f .env.live ]] || { echo "ERROR: .env.live not found"; exit 1; }
  [[ -x /tmp/eais-live && -x /tmp/sso-portal-live ]] || rebuild_bins

  set -a && source .env.live && set +a

  echo "==> Starting SSO Portal on http://$LAN_IP:$SSO_PORT ..."
  nohup /tmp/sso-portal-live >"$LOG_DIR/sso.log" 2>&1 &
  sleep 1

  echo "==> Starting EAIS Backend on http://$LAN_IP:$API_PORT ..."
  nohup /tmp/eais-live serve -addr "$LAN_IP:$API_PORT" >"$LOG_DIR/api.log" 2>&1 &
  for _ in $(seq 1 20); do
    curl -sf "http://$LAN_IP:$API_PORT/healthz" >/dev/null && break
    sleep 0.5
  done

  AUTO_TOKEN=""
  if [[ "${EAIS_DEV_AUTO_LOGIN:-false}" == "true" ]]; then
    AUTO_TOKEN="$(mint_token 2>/dev/null || true)"
  fi
  echo "==> Starting Web Console on http://$LAN_IP:$UI_PORT (SSO login enabled) ..."
  (
    cd "$ROOT_DIR/ui/web"
    VITE_PROXY_TARGET="http://$LAN_IP:$API_PORT" \
    VITE_SSO_PORTAL_URL="http://$LAN_IP:$SSO_PORT" \
    VITE_SSO_CLIENT_ID="eais-web" \
    VITE_DEV_AUTO_TOKEN="$AUTO_TOKEN" \
    VITE_DEV_AUTO_TENANT="$TENANT" \
    nohup bun run dev -- --host "$LAN_IP" --port "$UI_PORT" >"$LOG_DIR/ui.log" 2>&1 &
  )
  sleep 2
  status_stack
}

status_stack() {
  printf "SSO  (http://%s:%s): " "$LAN_IP" "$SSO_PORT"
  curl -sf -o /dev/null -w "HTTP %{http_code}\n" "http://$LAN_IP:$SSO_PORT/healthz" 2>/dev/null || echo "DOWN"
  printf "API  (http://%s:%s): " "$LAN_IP" "$API_PORT"
  curl -sf -o /dev/null -w "HTTP %{http_code}\n" "http://$LAN_IP:$API_PORT/healthz" 2>/dev/null || echo "DOWN"
  printf "UI   (http://%s:%s): " "$LAN_IP" "$UI_PORT"
  curl -sf -o /dev/null -w "HTTP %{http_code}\n" "http://$LAN_IP:$UI_PORT/" 2>/dev/null || echo "DOWN"
}

case "${1:-}" in
  start) start_stack ;;
  stop) stop_stack ;;
  restart) stop_stack && rebuild_bins && start_stack ;;
  rebuild) rebuild_bins ;;
  status) status_stack ;;
  token) mint_token ;;
  *) usage ;;
esac
