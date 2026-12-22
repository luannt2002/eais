---
name: eais-dynamic-qa-harness
description: Generic, schema-driven dynamic QA test-generation and multi-step flow audit skill for EAIS Project DB Agents and Unified /v1/ask Chatbots. Reads any project pack and DB schema, synthesizes 100-200 fresh randomized non-repeating questions per run (avoiding static test memorization and cache bias), audits both /v1/tools/sql/plan and /v1/ask multi-turn flows, and catches semantic SQL defects (over-join, SELECT *, missing COUNT(DISTINCT), missing soft-delete filter, bad aliases).
---

# EAIS Dynamic QA & Flow-Audit Harness — Progressive Disclosure Router

Avoid static-test cache bias (`SQLPlanCache`) by generating **100–200 fresh randomized questions** from any project pack + DB schema via `scripts/uat/dynamic_qa_harness.py` (paired with `scripts/uat/prod_suite.py` for RAGAS).

## 3-Stage Evaluation Flow
1. **BEFORE TEST (Readiness Gate):** Run `SQLPack.Validate()` + `PROJECT_PACK_LINT` (`blockers=0`), verify pack completeness (`tables_semantic`, `relationships`, `business_rules`, `breakdown`, `sensitive_columns`, `row_scope_rules`), and run a quick comprehension probe before burning tokens on 100+ queries.
2. **DURING TEST (Dynamic Run):**
   ```bash
   python3 scripts/uat/dynamic_qa_harness.py \
     --pack .uat/<project>_project_pack.json --use-token-tenant --count 100 --test-unified-ask
   ```
   Audits 7 randomized buckets (`single_table`, `join_1_n`, `relative_dates`, `colloquial_no_accent`, `multi_turn`, `adversarial_guard`, `unified_ask_chatbot`) for `STAR_SELECT_USED`, `OVER_JOIN`, `MISSING_COUNT_DISTINCT`, `MISSING_SOFT_DELETE_FILTER`, `TIMEZONE_MISSING`, and `CONTEXT_DROPPED`.
3. **AFTER TEST (Root-Cause Attribution):** Classify every failure strictly into `PACK_SCHEMA_GAP`, `SYSTEM_PROMPT_GAP`, `GUARDRAIL_GAP` (P0), or `MODEL_CAPABILITY_GAP` and track before/after deltas (`pass_rate_pct`, `semantic_warnings`, `p95_ms`, `cost_usd`).

## On-Demand Reference
Load `.agents/skills/eais-dynamic-qa-harness/references/semantic-audit-rules.md` ONLY when auditing the 5 `SELECT`/`GET` semantic levels or interpreting semantic warning codes.
