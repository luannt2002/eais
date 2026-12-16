---
name: eais-model-config-audit
description: Audits AI/LLM/Vision/Audio/Embed model configurations and harnesses across EAIS to prevent model-specific parameters (MaxTokens, ReasoningEffort, Temperature, Timeout, Thinking) from leaking into core logic. Enforces strict separation between Universal Core Defaults and Model-Specific ENV Profiles, and provides an empirical Model-Swap Calibration Probe flow to compute safe ENV values whenever switching models.
---

# EAIS Model-Config Audit & Model-Swap Calibration Skill (`eais-model-config-audit`)

## 1. Core Architectural Rule: The 2-Bucket Separation
Whenever a model fails during testing (e.g., reasoning-token starvation, truncated JSON, unsupported `reasoning` parameter, high latency), **NEVER hardcode a model-specific workaround inside Go/Python core logic**. Classify every parameter into one of exactly 2 buckets:

| Bucket | Definition | Where It Lives | Examples |
|---|---|---|---|
| **Bucket A — Universal Core Invariant** | Safe for **100% of models** (small, large, reasoning, non-reasoning, free, paid) across OpenAI-compatible gateways. | `intelligence/models/` (`ServiceConfig` fallbacks) | Omit `reasoning` when ENV is empty; safe fallback `max_tokens` (`4096` answer / `2048` vision & audio / `1024` rewrite) ONLY when `EAIS_<ROLE>_MAX_TOKENS` is unset; `RecoverModelJSON` fence/comma cleanup; `InspectRawImageBytes` preflight. |
| **Bucket B — Model-Specific Tested Profile** | Tuned specifically for ONE tested model/family; **NOT guaranteed safe** for other models (e.g., forcing `reasoning.effort="low"` can return `400` on non-reasoning models). | `.env` / `.env.live` / deployment config (documented in `.env.example`) | `EAIS_VISION_REASONING_EFFORT=low`, `EAIS_VISION_MAX_TOKENS=3072`, `EAIS_ANSWER_TEMPERATURE=0.0`, `EAIS_EMBED_DIM=4096`. |

---

## 2. Deterministic Audit Checklist (Run Before Every PR Touching `intelligence/models/` or `scripts/uat/`)
1. **Grep for hardcoded model-specific constants in core code:**
   ```bash
   grep -rnE "MaxTokens|ReasoningEffort|Temperature|Thinking|Effort|Timeout" \
     intelligence/models/ internal/runtime/ scripts/uat/ | grep -v "_test.go"
   ```
2. **Verify every role (`ANSWER`, `ANSWER_FAST`, `VISION`, `AUDIO`, `REWRITE`) reads from `ServiceFromEnv(role)`:**
   - `EAIS_<ROLE>_MAX_TOKENS` → `c.effectiveMaxTokens(universalFallback)`
   - `EAIS_<ROLE>_TEMPERATURE` → `c.Temperature`
   - `EAIS_<ROLE>_REASONING_EFFORT` → omitted when empty (`""`)
   - `EAIS_<ROLE>_MAX_RETRIES` → `c.MaxRetries`
3. **Zero model-name branching in core:** Reject any `if strings.Contains(model, "...")` that hardcodes behavior for a single model unless it lives in an explicit declarative profile registry.
4. **Label every tuning parameter in docs/reports:** Clearly tag each parameter as either **`[UNIVERSAL]`** or **`[TESTED ON <model_id> ONLY — re-probe on model swap]`**.

---

## 3. Empirical Model-Swap Calibration Flow (How to Compute Exact ENV Numbers for Any New Model)
Whenever you switch to a new model (bigger, smaller, free, or self-hosted), **do NOT guess `MAX_TOKENS` or `REASONING_EFFORT`**. Run the automated empirical probe:

```bash
python3 scripts/uat/model_swap_probe.py --role VISION
# Or for Answer LLM:
python3 scripts/uat/model_swap_probe.py --role ANSWER --model <new-model-id>
```

### What `model_swap_probe.py` Measures & Calculates Automatically
1. **Probe 1 — Schema & Reasoning Compatibility:** Sends a minimal structured JSON task *without* `reasoning` vs *with* `reasoning: {"effort": "low"}`:
   - If `with reasoning` returns `HTTP 400/422` → marks model **`NON_REASONING`** (`EAIS_<ROLE>_REASONING_EFFORT=` MUST stay empty!).
   - If `without reasoning` consumes `>= 80%` of `max_tokens` in `reasoning_tokens` (starving `message.content`) → marks model **`REASONING_STARVATION_RISK`** and recommends `EAIS_<ROLE>_REASONING_EFFORT=low`.
2. **Probe 2 — Empirical `MAX_TOKENS` Sizing Formula:**
   - Measures actual `reasoning_tokens + content_tokens` on a structured JSON extraction task.
   - Computes safe budget: `recommended_max_tokens = ceil((observed_reasoning + observed_content) * 2.0 / 512) * 512`, floored at `2048` (or `3072` for reasoning models).
3. **Probe 3 — JSON Adherence & Latency:**
   - Verifies strict JSON parseability (`RecoverModelJSON`) and reports latency `ms`.
4. **Output:** Prints a ready-to-copy `.env` block clearly tagged `[MODEL-SPECIFIC TUNING — measured on <model_id>]`.

---

## 4. Verification Suite: Testing Both Model Configs & Harness Lift
Run these 3 deterministic + empirical test layers whenever modifying model configs or harnesses:

1. **Layer 1 — Config Loader & Wire-Payload Contract Test (Go, 0 network, `< 0.1s`):**
   ```bash
   go test -v -count=1 -run "TestServiceFromEnv|TestServiceConfigFailClosed|TestVisionOmitsReasoning" ./intelligence/models
   ```
   Proves: ENV loading, fail-closed rejection on bad `MAX_TOKENS`/`TEMPERATURE`/`MAX_RETRIES`, omission of `reasoning` when ENV is empty, and exact forwarding when ENV is set.
2. **Layer 2 — Harness Unit & 2-Way Contract Suite (Go, 0 network, `< 0.3s`):**
   ```bash
   go test -v -count=1 -run "TestVision|TestImageGen|TestScoreVisionProbes|TestValidateVisionFindings|TestAssessImageQuality|TestRecoverModelJSON|TestTwoWay" ./intelligence/models
   ```
   Proves: Pre-LLM corrupt/tiny/blank rejection (`0` LLM calls), `FACTS_FROM_CODE` + `DHash`, `RecoverModelJSON` fence/comma cleanup, Evidence-Floor dedup, `CalibratedVisionScore`, and 2-way `Generate → Verify → Analyze`.
3. **Layer 3 — Live A/B Harness Ablation Proof (RAW Model vs EAIS 3-Tier Harness):**
   ```bash
   python3 scripts/uat/harness_ablation_test.py \
     --manifest /tmp/eais_vision_bench/manifest.json \
     --limit 3 --reasoning-effort low --max-tokens 3072
   ```
   Proves empirically on the **exact same model & images** that the 3-Tier Harness beats RAW (`delta_parse_ok >= 0`, lower `MAE`, `harness_wins: true`).

