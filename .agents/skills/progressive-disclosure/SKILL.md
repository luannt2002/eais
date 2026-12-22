---
name: progressive-disclosure
description: >-
  Portable Context Engineering & Progressive Disclosure architecture skill for any AI/software project.
  Applies 3-tier disclosure (Index/ID Card -> On-Demand Scope/Schema -> Raw/Sandbox Execution) across
  RAG document chunking, Text-to-SQL harnesses, Tool/MCP discovery, large logs/payloads, UI/UX, and
  agent rules/skills to eliminate context rot and cut input token cost by 60-85%.
---

# Progressive Disclosure — Portable Context Engineering Skill

Design every data-input, prompt, skill, and UI flow from **lightest index → scoped detail → raw execution** so neither humans nor LLMs drown in irrelevant context.

## Core Principle (Pre-LLM → LLM → Post-LLM)
- **Layer 1 (Always-On Index / ID Card):** Compact metadata (~15–25 tokens/item) sufficient to *decide* what to open next — NEVER dump full schemas, full docs, or 50 tool specs upfront.
- **Layer 2 (On-Demand Scope / Schema):** Deterministic Pre-LLM filter loads ONLY the top-K relevant chunks, tables (+ bounded FK bridges), tool schemas, or skill body.
- **Layer 3 (Raw / Sandbox Execution):** Heavy data stays in storage/sandbox; Post-LLM code enforces permissions, AST/guardrails, and returns compressed summaries.

## 5 Litmus Questions (Ask Before Every Design)
1. **What MUST NEVER be hidden?** Hard security invariants, permissions (RLS/RBAC, read-only), and safety guardrails stay always-on or enforced in deterministic code — never lazy-loaded.
2. **Is Layer 1 sharp enough to decide?** Vague titles (`"General"`, `"Notes"`) cause bad routing. Invest in crisp breadcrumbs (`Doc › Chapter › Section`), aliases, and clear trigger descriptions.
3. **Is layering actually warranted?** If total context fits in **5–10% of the context window** or is a single small document, **front-load directly** — don't over-engineer.
4. **Where are the hard brakes?** Cap routing depth (`max_depth = 1`), FK hops (`max_hops = 2`), schema/tool token budgets, and self-repair retries (`max_retries = 2`).
5. **When the agent fails, is it reasoning or Layer 1 metadata?** Check the trace first: if the agent never saw the right chunk/table/skill, fix Layer 1 titles/aliases/retrieval instead of bloating the system prompt.

## 4-Step Refactor Workflow (Any Repository)
1. **Baseline & Measure:** Count chars/tokens of always-on rules, skills, system prompts, and schema/tool payloads before editing.
2. **Split Rules & Skills:** Keep always-on rules `< 6K chars` (invariants + triggers only); keep each `SKILL.md` `< 4K chars` and move templates/tables/rubrics to `references/*.md`.
3. **Layer Data Inputs:** Apply DocCard + Breadcrumb Titles (RAG), Overview + Hybrid Retrieval + 2-Hop FK Bridge + Budget Cap (SQL), and Compact Index + `search_tools` (MCP/Tools).
4. **Verify Before → After:** Prove token reduction and confirm all tests, guardrails, and accuracy benchmarks stay green.

## On-Demand Reference
Load `references/blueprints.md` ONLY when implementing a specific blueprint (RAG, Text-to-SQL, Tool/MCP, Logs, or Skills) or copying the standalone bootstrap prompt for another project.
