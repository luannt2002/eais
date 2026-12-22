# Model-Config Audit — Empirical Sizing Formula & A/B Ablation Reference

## 1. Deterministic Grep Audit
```bash
grep -rnE "MaxTokens|ReasoningEffort|Temperature|Thinking|Effort|Timeout" \
  intelligence/models/ internal/runtime/ scripts/uat/ | grep -v "_test.go"
```
Verify every role (`ANSWER`, `ANSWER_FAST`, `VISION`, `AUDIO`, `REWRITE`) binds strictly via `ServiceFromEnv(role)`:
- `EAIS_<ROLE>_MAX_TOKENS` → `c.effectiveMaxTokens(universalFallback)`
- `EAIS_<ROLE>_TEMPERATURE` → `c.Temperature`
- `EAIS_<ROLE>_REASONING_EFFORT` → omitted when empty (`""`)
- `EAIS_<ROLE>_MAX_RETRIES` → `c.MaxRetries`

## 2. What `scripts/uat/model_swap_probe.py` Measures
1. **Schema & Reasoning Compatibility:** Compares no-`reasoning` vs `reasoning: {"effort": "low"}`:
   - `HTTP 400/422` with reasoning → marks **`NON_REASONING`** (`EAIS_<ROLE>_REASONING_EFFORT=` MUST stay empty).
   - `>= 80%` `max_tokens` consumed by `reasoning_tokens` → marks **`REASONING_STARVATION_RISK`** and recommends `EAIS_<ROLE>_REASONING_EFFORT=low`.
2. **Empirical `MAX_TOKENS` Formula:** `ceil((observed_reasoning + observed_content) * 2.0 / 512) * 512`, floored at `2048` (`3072` for reasoning models).
3. **JSON Adherence & Latency:** Verifies `RecoverModelJSON` parseability and prints a ready-to-copy `.env` block.

## 3. Live A/B Harness Ablation Proof (RAW Model vs 3-Tier Harness)
```bash
python3 scripts/uat/harness_ablation_test.py \
  --manifest /tmp/eais_vision_bench/manifest.json \
  --limit 3 --reasoning-effort low --max-tokens 3072
```
Proves on the exact same model & images that the 3-Tier Harness beats RAW (`delta_parse_ok >= 0`, lower `MAE`, `harness_wins: true`).
