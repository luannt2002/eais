#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
LAN_IP="${EAIS_LAN_IP:-10.0.1.16}"
API_PORT="${EAIS_API_PORT:-8080}"
TENANT="${EAIS_DEV_TENANT:-enterprise-prod}"

TOK="$("$ROOT_DIR/scripts/dev/lan_stack.sh" token)"

python3 - "$TOK" "http://$LAN_IP:$API_PORT" "$TENANT" <<'PY'
import sys, json, urllib.request

tok, base, tenant = sys.argv[1:4]
headers = {"Authorization": f"Bearer {tok}", "X-Tenant-Hint": tenant}
docs = json.loads(urllib.request.urlopen(urllib.request.Request(f"{base}/v1/documents", headers=headers)).read())["documents"]

print(f"High-Trust Chunk Audit ($0 LLM) — Tenant: {tenant} ({len(docs)} documents)\n")
total_chunks = 0
total_defects = 0
pass_docs = 0

for d in docs:
    ins = json.loads(urllib.request.urlopen(urllib.request.Request(f"{base}/v1/documents/{d['id']}/inspect", headers=headers)).read())["inspect"]
    sc = ins["scorecard"]
    au = ins["audit"]
    total_chunks += sc["total_chunks"]
    total_defects += len(au["defects"])
    if au["verdict"] == "PASS":
        pass_docs += 1
    print(f"[{au['verdict']:4s}] {au['scores']['overall']:3d}/100 | recall@3={au['self_recall_at_3']*100:3.0f}% | chunks={sc['total_chunks']:3d} | defects={len(au['defects']):2d} | {d['title']}")
    by_code = {}
    for df in au["defects"]:
        by_code.setdefault(df["code"], []).append(df)
    for code, items in by_code.items():
        print(f"       - {code} x{len(items)}: {items[0].get('detail', '')}")

print(f"\nSummary: {pass_docs}/{len(docs)} PASS | {total_chunks} total chunks | {total_defects} total defects")
PY
