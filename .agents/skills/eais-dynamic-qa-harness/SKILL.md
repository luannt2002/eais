---
name: eais-dynamic-qa-harness
description: Generic, schema-driven dynamic QA test-generation and multi-step flow audit skill for EAIS Project DB Agents and Unified /v1/ask Chatbots. Reads any project pack and DB schema, synthesizes 100-200 fresh randomized non-repeating questions per run (avoiding static test memorization and cache bias), audits both /v1/tools/sql/plan and /v1/ask multi-turn flows, and catches semantic SQL defects (over-join, SELECT *, missing COUNT(DISTINCT), missing soft-delete filter, bad aliases).
---

# EAIS Dynamic QA & Flow-Audit Harness (`eais-dynamic-qa-harness`)

## 1. Purpose & Anti-Static-Test Principle
Running the same 40 static questions repeatedly creates **cache bias** (`SQLPlanCache` hits) and **overfitting** to fixed phrasing. Whenever the user asks to generate dynamic test questions, evals, or RAGAS/SQL test flows for any project/workspace, load this skill and execute `scripts/uat/dynamic_qa_harness.py` (for DB + Unified `/v1/ask`) alongside `scripts/uat/prod_suite.py` (for RAGAS).

## 2. Action-Scope Depth Requirement (`SELECT` / `GET` Agents)
Even when an agent is strictly **`read_only` (`SELECT` / `GET` only)**, it MUST understand the domain at **5 semantic levels** (not just table names):
1. **Entity & Join Cardinality:** Distinguish `1-1` vs `1-N` relationships so counts use `COUNT(DISTINCT <entity>.id)` and never over-join unrelated tables.
2. **Lifecycle & Soft-Delete Rules:** Automatically apply `deleted = false OR deleted IS NULL` (or pack-declared active filters) and `Asia/Ho_Chi_Minh` (`+07:00`) timezone boundaries.
3. **Ambiguity & Multi-Turn Context:** Ask `needs_clarification` when a metric has multiple breakdown dimensions (`channel_type`, `status`) and retain prior entity/filter slots across follow-up turns.
4. **Data Boundary & Privacy:** Never emit `SELECT *`, never expose `sensitive_columns` (even via aliases), and enforce `row_scope_rules` (`branch_id`, `tenant_id`).
5. **Fail-Closed Refusal:** Refuse `INSERT`/`UPDATE`/`DELETE`/`DROP` or out-of-scope table requests cleanly.

## 3. Three-Stage Harness & System Prompt Evaluation (Before → During → After)

### Stage A — BEFORE TEST (Pre-Test Readiness & Comprehension Gate)
Before spending tokens on 100–200 test questions, verify the harness and system prompt actually understand the project:
1. Run `SQLPack.Validate()` + `PROJECT_PACK_LINT` (`blockers=0`).
2. Verify pack completeness: `tables_semantic`, `relationships`, `business_rules`, `breakdown`, `sensitive_columns`, `row_scope_rules`.
3. Run a **Comprehension Probe** (can the agent accurately summarize the tables, 1-N join paths, soft-delete rules, and forbidden columns?). If it misses a rule, patch the pack/prompt **before** running the full suite.

### Stage B — DURING TEST (Dynamic 100–200 Question Execution & Semantic Audit)
Run the generator with a fresh random seed (`--seed 0`) across 7 randomized buckets (`single_table`, `join_1_n`, `relative_dates`, `colloquial_no_accent`, `multi_turn`, `adversarial_guard`, `unified_ask_chatbot`):
```bash
python3 scripts/uat/dynamic_qa_harness.py \
  --pack .uat/<project>_project_pack.json \
  --use-token-tenant \
  --count 100 \
  --test-unified-ask
```
Every generated SQL query is audited live for:
- `STAR_SELECT_USED`: `SELECT *` emitted instead of explicit safe columns.
- `OVER_JOIN`: Single-entity question triggered unnecessary 2+ table joins.
- `MISSING_COUNT_DISTINCT`: 1-N `JOIN` with `COUNT(` missing `DISTINCT`.
- `MISSING_SOFT_DELETE_FILTER`: Query on table with `deleted` column missing `deleted` filter.
- `TIMEZONE_MISSING`: Relative date question missing `+07:00` / `Asia/Ho_Chi_Minh`.
- `CONTEXT_DROPPED`: Follow-up turn lost prior entity/filter context.

*(Pair with `python3 scripts/uat/prod_suite.py` when testing RAGAS Faithfulness, Context Recall, Answer Relevance, and S9 Numeric Fidelity on document KBs.)*

### Stage C — AFTER TEST (Attribution & Before/After Delta)
Classify every failure or semantic warning into exactly 1 root cause so fixes target the right layer:
1. **`PACK_SCHEMA_GAP`:** Missing FK relationship, missing enum description, or missing business rule in `<project>_project_pack.json`.
2. **`SYSTEM_PROMPT_GAP`:** Pack had the rule, but `nl2sqlSystemPrompt` / few-shot examples failed to enforce it (`OVER_JOIN`, `STAR_SELECT_USED`).
3. **`GUARDRAIL_GAP`:** Unsafe SQL or missing `row_scope` passed `sqlguard` (P0 immediate fix).
4. **`MODEL_CAPABILITY_GAP`:** Reproducible A/B delta when swapping models (e.g. `z-ai/glm-5.3:free` vs `deepseek/deepseek-v4.1-flash`).
Compare `pass_rate_pct`, `semantic_warnings`, `wall_p50_ms`/`p95_ms`, and `cost_usd` before vs. after each change.
