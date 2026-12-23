#!/usr/bin/env bash
set -euo pipefail

# Reusable EAIS Trace, Latency Waterfall, Excessive-Call & Cost Audit Script
# Usage: ./scripts/dev/audit_trace_perf.sh [TENANT_ID] [LIMIT] [LOG_FILE]

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT_DIR"

if [[ -f .env.live ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env.live
  set +a
fi

TENANT_ID="${1:-enterprise-prod}"
LIMIT="${2:-15}"
LOG_FILE="${3:-}"
DSN="${EAIS_DATABASE_URL:-${EAIS_PG_DSN:-}}"

if [[ -z "$DSN" ]]; then
  echo "ERROR: EAIS_DATABASE_URL is not set (check .env.live)" >&2
  exit 1
fi

python3 - "$DSN" "$TENANT_ID" "$LIMIT" "$LOG_FILE" <<'PYEOF'
import json
import subprocess
import sys
from collections import Counter

dsn, tenant_id, limit_str, log_file = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
limit = int(limit_str)

def run_sql(sql: str) -> str:
    full = f"BEGIN; SET LOCAL eais.tenant_id = '{tenant_id}'; {sql}; COMMIT;"
    return subprocess.check_output(["psql", dsn, "-t", "-A", "-F", "\t", "-c", full], text=True)

print("========================================================================")
print(f" EAIS TRACE, LATENCY WATERFALL, EXCESSIVE-CALL & COST AUDIT ({tenant_id})")
print("========================================================================\n")

# 1. Step-by-step latency waterfall + anomaly detection
sql_traces = f"""
SELECT trace_id, to_char(recorded_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'MM-DD HH24:MI:SS'),
       outcome, route, total_ms, left(question, 65), spans::text, steps::text
FROM eais_decision_records
ORDER BY recorded_at DESC
LIMIT {limit}
"""
raw = run_sql(sql_traces).strip()
anomalies = []
print(f"--- [1] LATEST {limit} TRACES: STEP-BY-STEP TIMING (Start->End) & ANOMALIES ---")
for line in raw.splitlines():
    if "\t" not in line:
        continue
    tid, ts, outcome, route, total_ms_s, q, spans_raw, steps_raw = line.split("\t", 7)
    total_ms = int(total_ms_s or 0)
    spans = json.loads(spans_raw) if spans_raw.startswith("[") else []
    steps = json.loads(steps_raw) if steps_raw.startswith("[") else []

    code_ms = 0
    ext_ms = 0
    parts = []
    flags = []
    retrieve_cnt = 0
    gen_cnt = 0
    for sp in spans:
        name = sp.get("name", "")
        ms = int(sp.get("ms", 0))
        s_ms = sp.get("start_ms")
        e_ms = sp.get("end_ms")
        rng = f"[{s_ms}->{e_ms}ms]" if isinstance(s_ms, int) and isinstance(e_ms, int) else ""
        if name in ("retrieve", "generate", "generate_repair", "generate_escalate"):
            ext_ms += ms
        else:
            code_ms += ms
        if name == "retrieve":
            retrieve_cnt += 1
        if name in ("generate", "generate_repair", "generate_escalate"):
            gen_cnt += 1
        if name == "intent" and ms > 100:
            flags.append(f"SLOW_INTENT({ms}ms)")
        if name == "generate_repair":
            flags.append(f"S9_REPAIR({ms}ms)")
        if name == "generate_escalate":
            flags.append(f"ESCALATE({ms}ms)")
        if ms > 0 or name in ("retrieve", "generate"):
            parts.append(f"{name}={ms}ms{rng}")

    if retrieve_cnt > 1:
        flags.append(f"MULTI_RETRIEVE({retrieve_cnt}x)")
    if gen_cnt > 1:
        flags.append(f"MULTI_LLM({gen_cnt}x)")
    for st in steps:
        if st.get("stage") == "S8" and "extractive (dự phòng" in str(st.get("reason", "")):
            flags.append("EXTRACTIVE_FALLBACK")

    flag_str = f"  !! {', '.join(flags)}" if flags else ""
    if flags:
        anomalies.append((tid, q, flags))
    print(f"[{ts}] {tid[:13]} | {outcome}/{route} | total={total_ms}ms (EAIS={code_ms}ms, ExtAPI={ext_ms}ms){flag_str}")
    print(f"    Q: {q}")
    print(f"    Spans: {', '.join(parts) if parts else '(pre-LLM fast path)'}")

# 2. Multi-call / Cost / Prompt Cache Hit Audit
print("\n--- [2] TOKEN BURN, PROMPT CACHE HIT & MULTI-CALL AUDIT (eais_usage_records) ---")
sql_usage = """
SELECT model,
       COUNT(DISTINCT trace_id) AS traces,
       COUNT(*) AS llm_calls,
       ROUND(COUNT(*)::numeric / GREATEST(COUNT(DISTINCT trace_id), 1), 2) AS calls_per_trace,
       SUM(input_tokens) AS in_tok,
       SUM(output_tokens) AS out_tok,
       SUM(cache_read) AS cache_tok,
       ROUND(100.0 * SUM(cache_read) / GREATEST(SUM(input_tokens), 1), 1) AS cache_pct
FROM eais_usage_records
GROUP BY model
ORDER BY llm_calls DESC
"""
print("MODEL                                | TRACES | CALLS | CALLS/TURN | IN_TOK  | OUT_TOK | CACHE_TOK | CACHE%")
for line in run_sql(sql_usage).strip().splitlines():
    if "\t" not in line:
        continue
    m, tr, calls, cpt, in_t, out_t, c_t, c_pct = line.split("\t")
    print(f"{m:<36} | {tr:>6} | {calls:>5} | {cpt:>10} | {in_t:>7} | {out_t:>7} | {c_t:>9} | {c_pct:>5}%")

# 3. Excessive LLM calls per single trace
sql_heavy = """
SELECT trace_id, COUNT(*) AS calls, SUM(input_tokens) AS in_tok, SUM(output_tokens) AS out_tok
FROM eais_usage_records
GROUP BY trace_id
HAVING COUNT(*) > 2
ORDER BY calls DESC, in_tok DESC
LIMIT 10
"""
heavy_lines = [l for l in run_sql(sql_heavy).strip().splitlines() if "\t" in l]
print(f"\n--- [3] EXCESSIVE LLM CALLS (>2 calls / 1 turn): {len(heavy_lines)} trace(s) ---")
for line in heavy_lines:
    tid, calls, in_t, out_t = line.split("\t")
    print(f"  !! trace={tid} | llm_calls={calls} | in_tok={in_t} | out_tok={out_t}")

# 4. QA Feedback board summary
sql_fb = """
SELECT status, severity, COUNT(*)
FROM eais_qa_feedback
GROUP BY status, severity
ORDER BY status, severity
"""
fb_lines = [l for l in run_sql(sql_fb).strip().splitlines() if "\t" in l]
print("\n--- [4] QA FEEDBACK SUMMARY (eais_qa_feedback) ---")
if not fb_lines:
    print("  (empty)")
else:
    for line in fb_lines:
        st, sev, cnt = line.split("\t")
        print(f"  status={st:<12} severity={sev:<4} count={cnt}")

# 5. Optional HTTP log burst detector (catches UI polling/re-render storms like GET /qa-feedback)
if log_file:
    print(f"\n--- [5] HTTP REQUEST BURST AUDIT ({log_file}) ---")
    counts = Counter()
    with open(log_file, errors="ignore") as f:
        for raw_line in f:
            raw_line = raw_line.strip()
            if not raw_line.startswith("{"):
                continue
            try:
                obj = json.loads(raw_line)
            except Exception:
                continue
            if obj.get("msg") == "yêu cầu":
                key = f"{obj.get('method')} {obj.get('path')} [{obj.get('status')}]"
                counts[key] += 1
    for k, v in counts.most_common(12):
        warn = "  !! BURST WARNING" if v >= 20 else ""
        print(f"  {v:>4}x  {k}{warn}")

print("\n--- SUMMARY ---")
print(f"Anomalous traces in last {limit}: {len(anomalies)}")
PYEOF
