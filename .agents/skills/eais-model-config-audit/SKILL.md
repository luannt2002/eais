---
name: eais-model-config-audit
description: Audits AI/LLM/Vision/Audio/Embed model configurations and harnesses across EAIS to prevent model-specific parameters (MaxTokens, ReasoningEffort, Temperature, Timeout, Thinking) from leaking into core logic. Enforces strict separation between Universal Core Defaults and Model-Specific ENV Profiles, and provides an empirical Model-Swap Calibration Probe flow to compute safe ENV values whenever switching models.
---

# EAIS Model-Config Audit & Calibration — Progressive Disclosure Router

## Core Rule: Strict 2-Bucket Separation
Never hardcode model-specific workarounds inside Go/Python core logic:
- **Bucket A — Universal Core Invariant (`intelligence/models/`):** Safe for 100% of models (`reasoning` omitted when ENV is empty; safe fallback `max_tokens` only when unset; `RecoverModelJSON`; `InspectRawImageBytes` preflight).
- **Bucket B — Model-Specific Tested Profile (`.env` / deployment config):** Tuned for ONE model (`EAIS_VISION_REASONING_EFFORT`, `EAIS_VISION_MAX_TOKENS`, `EAIS_ANSWER_TEMPERATURE`, `EAIS_EMBED_DIM`) — always tag `[TESTED ON <model_id> ONLY]`.

## Fast Audit & Calibration Commands
1. **Audit core for leaks:** Every role (`ANSWER`, `ANSWER_FAST`, `VISION`, `AUDIO`, `REWRITE`) must read from `ServiceFromEnv(role)` with zero `if strings.Contains(model, ...)` branching.
2. **Empirical Model-Swap Probe:** `python3 scripts/uat/model_swap_probe.py --role VISION` (or `--role ANSWER --model <id>`).
3. **Contract Tests (<0.3s, 0 network):**
   `go test -v -count=1 -run "TestServiceFromEnv|TestServiceConfigFailClosed|TestVision|TestRecoverModelJSON" ./intelligence/models`

## On-Demand Reference
Load `.agents/skills/eais-model-config-audit/references/calibration-and-ablation.md` ONLY when running the empirical `model_swap_probe.py` sizing formula or live A/B harness ablation (`scripts/uat/harness_ablation_test.py`).
