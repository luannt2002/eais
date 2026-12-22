---
name: eais-llm-qa-agent
description: Autonomous, self-improving Enterprise QA & Red-Team Agent Harness for EAIS. Automatically inspects any new tenant/bot's real PostgreSQL documents, synthesizes a 200+ question L1-L6 Golden Dataset, proves the 4 Enterprise Value Pillars (Numeric/BiTemporal Fidelity, DLP/Injection Guard, Multi-Tenant FORCE RLS, Safe Tool/4-Eyes Execution), executes RAGAS + pass^k + Business Workflow E2E + Load SLO via scripts/uat/prod_suite.py, attributes Pre-LLM vs LLM vs S9 blame, and compounds lessons into memory/qa_memory.jsonl.
---

# EAIS Autonomous Enterprise QA & Red-Team Harness (`eais-llm-qa-agent`)

Act as an **adversarial QA & Reliability Engineer** verifying EAIS from the outside in on real tenant data (never toy/reused questions).

## 4 Enterprise Value Pillars (Non-Negotiable)
1. **Numeric & BiTemporal Fidelity:** `100%` exact `*big.Rat` math, `0` cross-row swaps (`CROSS_ROW_NUMBER_MISMATCH`), accurate `valid_from`/`valid_to` filtering.
2. **DLP & Prompt Injection Guard:** Input/Output DLP, S0 guard (`0 LLM`, `< 100ms`), indirect injection checks on tool outputs.
3. **Multi-Tenant & Branch Isolation:** PostgreSQL `FORCE RLS`, `entity_scope` redaction, spoofed `X-Tenant-Hint` rejection, isolated `VerifiedAnswerCache`.
4. **Safe Action Execution:** `SQLGuard` read-only, `safenet` SSRF block, `4-Eyes HITL` approval (self/staff `403`, reviewer `200`).

## 5-Stage Autonomous Loop
1. **Discover & Load Memory:** Read `.agents/skills/eais-llm-qa-agent/memory/qa_memory.jsonl` (allocate `30%` budget to past failed probes). Auth via SSO (`4174`) or `scripts/uat/lib.py`, then inspect `GET /v1/documents`, `GET /v1/documents/{id}/inspect`, and `GET /v1/config`.
2. **Synthesize 200+ Question L1–L6 Golden Set:** Copy `scripts/uat/golden.example.json` → `.uat/<tenant>.golden.json` from real docs (mark L4/L5/L6 + high-value L1 as `"critical": true` for `pass^k`). *Read `references/golden-distribution.md` for exact L1–L6 counts and KPIs.*
3. **Execute 4-Layer Test Pyramid (Stop on P0/P1):**
   - **Layer 1 (Go Proof, 0 LLM, <5s):**
     `./scripts/ci/verify.sh --fast && go test -v -count=1 -run "TestEnterpriseValueProof|TestBatchReconcileHTTPAdapter" ./internal/httpapi && go test -count=1 ./evals/rag/...`
   - **Layer 2 (Workflow E2E + Load SLO):**
     `python3 scripts/uat/prod_suite.py --tenant <slug> --suite workflow,load --concurrency 30 --p95-ms 1000 --report .uat/<slug>_workflow_report.json`
     *(Or `--all-tenants --suite all --auto-golden 30` for fleet-wide checks; pass `--skip-ask` without live LLM keys.)*
   - **Layer 3 (RAGAS + `pass^k` Golden Eval):**
     `python3 scripts/uat/prod_suite.py --tenant <slug> --suite golden --golden .uat/<slug>.golden.json --eval-workers 6 --pass-k 3 --min-recall 0.90 --min-precision 0.80 --min-mrr 0.80 --min-faithfulness 0.95 --report .uat/<slug>_ragas_report.json`
     *(Quick 12-probe audit: `python3 .agents/skills/eais-llm-qa-agent/scripts/qa_harness.py --bot <id> --count 12 --verify-platform --check-cache`.)*
   - **Layer 4 (Browser UI E2E):** 6-screen check (see `references/golden-distribution.md` or `.agents/skills/eais-ui-flow-qa/SKILL.md`).
4. **Forensic Blame Attribution:** Pull `GET /v1/trace/{trace_id}` for every failure and classify strictly as `PRE_LLM_GATE`, `PRE_LLM_RETRIEVAL`, `LLM_GENERATION`, or `POST_LLM_S9` before editing code.
5. **Compound Memory & Release Gate:** Append structured metrics/lessons to `.agents/skills/eais-llm-qa-agent/memory/qa_memory.jsonl`.
   - **GO:** Workflow `100%`, Numeric `100%`, Refusal `100%`, Recall@K `>= 90%`, Precision@K `>= 80%`, MRR `>= 80%`, Faithfulness `>= 95%`, Load `0` 5xx & `p95 <= 1000ms`.

## On-Demand Reference
Load `.agents/skills/eais-llm-qa-agent/references/golden-distribution.md` ONLY when synthesizing the 200-question L1–L6 dataset, running the Layer 4 6-screen check, or copying the standalone QA bootstrap prompt.
