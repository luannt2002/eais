# EAIS Vision, Image-Gen & Autonomous QA Harness Blueprint

This document maps modern **Teacher-to-Harness Distillation** research (optimizing Pre-LLM code, closed prompts, and Post-LLM deterministic guards *before* spending GPU budget on weight fine-tuning) directly into EAIS production modules.

---

## 1. Research Foundations Mapped to EAIS

| Research Pillar | Core Principle | EAIS Production Implementation |
|---|---|---|
| **DSPy & MIPROv2** *(Stanford, 2024)* | Replace brittle prose prompts with typed signatures, closed outputs, and metric-driven compilation. | `intelligence/models/vision.go`, `intelligence/models/vision_preflight.go`, `intelligence/models/vision_harness_pipeline.go` |
| **GEPA (Genetic-Pareto Reflective Evolution)** & **TextGrad** *(2024–2025)* | Read execution traces & failure logs to propose concrete rule/prompt patches without RL/GPU rollouts. | `scripts/uat/harness_train_loop.py` (`propose_harness_patches`), `scripts/uat/harness_optimize_loop.py` |
| **Meta Pseudo Labels** *(Pham et al., CVPR 2021)* | Break single-teacher echo-chamber using human ground truth as the outer calibration objective. | `scripts/uat/distill_harness.py` (Cohen's $\kappa$, Teacher Disagreement Ceiling MAE, Tri-State `PASS/FAIL/UNMEASURED`) |
| **Beyond Neural Scaling Laws / Core-Set Pruning** *(Sorscher et al., NeurIPS 2022)* | Keep high-information human/hard/disagreement examples (`KEEP_CORE`); compact & prune redundant blobs (`PRUNABLE`). | `scripts/uat/distill_harness.py` (`KEEP_CORE` vs `PRUNABLE` pruning gate) |
| **RAGAS & Tau-Bench `pass^k`** | Measure `Context Precision@K`, `Context Recall@K`, `MRR`, `Faithfulness (S9)`, `Numeric Fidelity`, and multi-trial consistency. | `evals/rag/ragas_metrics.go`, `scripts/uat/prod_suite.py`, `scripts/uat/golden_synth.py` |

---

## 2. 3-Tier Runtime Harness Architecture (Vision & Image-Gen)

### A. Vision / Image Analysis Flow (`POST /v1/ask` with image attachments)
1. **Tier 1 — Pre-LLM Deterministic Preflight (0 LLM tokens, `< 1ms`):**
   - `intelligence/models/vision_preflight.go` (`InspectImagePreflight`, `InspectRawImageBytes`): validates base64, decodes PNG/JPEG/GIF header & pixels, rejects corrupt/tiny (`<16px`)/oversized (`>16384px`)/blank-monochrome images before calling any model.
   - `intelligence/models/vision_harness_pipeline.go` (`AssessImageQuality`): computes `LumStd`, `WhiteRatio`, and `BottomBlankRatio` (`ok | suspect | near-blank | blank`) to catch failed/lazy-load renders.
   - Computes `SHA-256` + 64-bit perceptual `DHash` for duplicate short-circuiting and injects `FACTS_FROM_CODE` into the prompt.
2. **Tier 2 — Closed-Ended Structured Vision Extraction:**
   - `intelligence/models/vision.go`: enforces closed JSON (`doc_type`, `ocr_text`, `visual_summary`, `fields`, `confidence`, `anomalies[]`, `unreadable_regions[]`).
3. **Tier 3 — Post-LLM Deterministic Guard & Scoring:**
   - `intelligence/models/vision_harness_pipeline.go` (`RecoverModelJSON`): strips markdown fences & trailing commas; cleanly isolates `parse_fail` from `ok`.
   - `execution/pipeline/media_preprocess.go`: blocks `VISUAL_PROMPT_INJECTION` (including `suspected_injection` anomaly flags) before S8.

---

## 3. Standard CLI Commands (Universal Across All Projects, Bots & Tenants)

```bash
# 1. Universal All-Tenants QA + Auto-Golden + RAGAS + pass^k + Load SLO
python3 scripts/uat/prod_suite.py \
  --all-tenants --suite all --auto-golden 30 --eval-workers 6 --pass-k 3 \
  --report .uat/all_tenants_qa_matrix.json

# 2. Live Vision Image Node Harness + Distillation Trace Recording
python3 scripts/uat/vision_harness.py \
  --tenant <tenant-slug> --distill-out .uat/<tenant-slug>_vision_distill.jsonl

# 3. Offline "Train Harness" Loop (0 GPU, 0 LLM Replay — Distill + Optimize + Patch Proposals)
python3 scripts/uat/harness_train_loop.py \
  --input .uat/<tenant-slug>_vision_distill.jsonl \
  --out-dir .uat/harness_train
```
