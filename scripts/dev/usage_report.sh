#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT_DIR"

[[ -f .env.live ]] || { echo "ERROR: .env.live not found"; exit 1; }
set -a && source .env.live && set +a

TENANT="${EAIS_DEV_TENANT:-enterprise-prod}"

echo "=== ACTIVE RUNTIME MODEL CONFIG (.env.live) ==="
printf "  ANSWER_MODEL     : %s (effort=%s, max_tokens=%s, gateway=%s)\n" "${EAIS_ANSWER_MODEL:-}" "${EAIS_ANSWER_REASONING_EFFORT:-default}" "${EAIS_ANSWER_MAX_TOKENS:-auto}" "${EAIS_ANSWER_GATEWAY_PROVIDER:-auto}"
printf "  FALLBACK_MODEL   : %s\n" "${EAIS_ANSWER_FALLBACK_MODEL:-off}"
printf "  RERANK           : %s / %s\n" "${EAIS_RERANK_PROVIDER:-off}" "${EAIS_RERANK_MODEL:-}"
printf "  EMBED            : %s / %s (%sd) | vector=%s\n" "${EAIS_EMBED_PROVIDER:-off}" "${EAIS_EMBED_MODEL:-}" "${EAIS_EMBED_DIM:-}" "${EAIS_VECTOR_BACKEND:-memory}"
printf "  VISION           : %s / %s\n" "${EAIS_VISION_PROVIDER:-off}" "${EAIS_VISION_MODEL:-}"
printf "  REWRITE          : %s\n" "${EAIS_REWRITE_PROVIDER:-off (room_context 3 turns)}"
printf "  WORKING_BRIEF    : %s\n\n" "${EAIS_ENABLE_WORKING_BRIEF:-false}"

echo "=== LIVE TOKEN USAGE & CACHE HIT ($TENANT) ==="
psql "$EAIS_PG_ADMIN_DSN" -c "
SELECT
  model,
  count(*) AS traces,
  sum(calls) AS llm_calls,
  sum(input_tokens) AS in_tok,
  sum(output_tokens) AS out_tok,
  sum(cache_read) AS cache_read,
  CASE WHEN sum(input_tokens) > 0
       THEN round((sum(cache_read)::numeric / sum(input_tokens)::numeric) * 100, 1)
       ELSE 0 END AS cache_pct
FROM eais_usage_records
WHERE tenant_id = '$TENANT'
GROUP BY model
ORDER BY traces DESC;
"
