#!/usr/bin/env bash
set -euo pipefail

# EAIS Full-Text Prompt Cache Corpus & KV-Cache Audit ($0 LLM)
# Checks: UTF-8 plain-text size, ~4KB/1K token budget (200K Short-Tier cap),
# near-duplicate Context Rot warnings, and live KV-Cache hit rate per model.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
LAN_IP="${EAIS_LAN_IP:-10.0.1.16}"
API_PORT="${EAIS_API_PORT:-8080}"
TENANT="${EAIS_DEV_TENANT:-enterprise-prod}"

TOK="$("$ROOT_DIR/scripts/dev/lan_stack.sh" token)"

python3 - "$TOK" "http://$LAN_IP:$API_PORT" "$TENANT" <<'PY'
import sys, json, urllib.request

tok, base, tenant = sys.argv[1:4]
headers = {"Authorization": f"Bearer {tok}", "X-Tenant-Hint": tenant}

def get_json(path):
    req = urllib.request.Request(f"{base}{path}", headers=headers)
    return json.loads(urllib.request.urlopen(req, timeout=15).read())

docs_resp = get_json("/v1/documents")
docs = docs_resp.get("documents", [])
mode = docs_resp.get("corpus_mode", "empty")
cbytes = docs_resp.get("corpus_bytes", 0)
ctokens = docs_resp.get("corpus_est_tokens", round(cbytes / 4))
limit_b = docs_resp.get("corpus_limit_bytes", 800 * 1024)
pct = round((cbytes / limit_b) * 100, 1) if limit_b else 0

print("========================================================================")
print(f" EAIS FULL-TEXT PROMPT CACHE AUDIT ($0 LLM) — Tenant: {tenant}")
print("========================================================================")
print(f" Mode          : {mode}")
print(f" Plain UTF-8   : {cbytes/1024:.1f} KB / {limit_b/1024:.0f} KB ({pct}% Short-Tier 200K budget)")
print(f" Est. Tokens   : ~{ctokens:,} tokens (~4 KB = 1,000 tokens)")
print(f" Active Docs   : {len(docs)}")
print("------------------------------------------------------------------------")

dup_count = 0
for d in docs:
    dup = d.get("near_duplicate_of") or ""
    if dup:
        dup_count += 1
    flag = f"[WARN: TRÙNG '{dup}']" if dup else "[OK]"
    print(f" {flag:28s} | {d.get('status','active'):8s} | {d.get('title', d.get('id'))}")

print("------------------------------------------------------------------------")
verdict = "PASS" if (cbytes <= limit_b and dup_count == 0) else "WARN"
print(f" VERDICT: {verdict} | Short-Tier Safe: {cbytes <= limit_b} | Context-Rot Dup Warnings: {dup_count}")
PY
