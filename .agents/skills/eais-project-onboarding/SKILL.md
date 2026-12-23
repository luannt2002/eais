---
name: eais-project-onboarding
description: End-to-end onboarding harness, system prompt, and configuration protocol for plugging a new customer, tenant, workspace, or bot into EAIS (RAG documents, PostgreSQL/MySQL/MongoDB read-only SQL, tabular Quarantine, or Hybrid). Use when onboarding a new tenant/workspace/bot, turning uploaded client docs/schemas into a ready-to-run harness + system prompt + config bundle, or before writing any project pack. Never hardcodes project logic in Go.
---

# EAIS Tenant & Workspace Bot Onboarding (Layer 1 Router)

**Core Principle:** 1 Locked Engine (`core/auth`, `core/policy`, `pkg/sqlguard`, `pkg/guardrails`, `execution/dataguard`), N Declarative Harnesses (`ConfigBundle` + `instructions` + Project Pack). Never hardcode customer logic, industry vocabulary, or open-ended natural-language `strings.Contains` keyword-list intent guessers in Go — route human speech understanding through Always-Available Context or a Type-Safe JSON Decision Model (`EAIS_REWRITE_*`, e.g. `google/gemini-2.5-flash-lite` / `openai/gpt-4.1-nano`).

## 6-Step Onboarding Workflow (Run in Order)
1. **Classify Bot Mode & Lane (Do Not Mix Lanes):**
   - `docs_only` → RAG docs via `POST /v1/ingest/upload` (`valid_from`/`valid_to`).
   - `sql_only` → Read-only DB via Vault + `allowed_tables` + `sql_templates`.
   - `tabular_quarantine` → Strict `*big.Rat` money/reconcile CSV/XLSX via `sources.yaml` + `POST /v1/ingest` (never mix with `/v1/ingest/upload`).
   - `hybrid` → Explicit routing between RAG and DB.
2. **Audit 6 Core Defaults:** Check `timezone`/`dlp_profile`, default `director` role, `WorkingBrief` slots (`time_range`, `amount_vnd`), `VND` fallback vs `units.json`, `extra.quota` + `EAIS_QUOTA_FAIL_CLOSED=true`, and language. *(Load `.agents/skills/eais-project-onboarding/references/onboarding-templates.md` §1 for exact file pointers & overrides.)*
3. **Draft System Prompt (`c1` Soft Layer Only — Progressive Disclosure):** Keep always-on `system_prompt` thin (`<= 1,400 chars / ~350 tok`) with 5 blocks (`Identity & Tone`, `Hard Business Gates`, `Layer-2 Knowledge Index`, `Grounded S9 Rules`, `Handoff Trigger`) — move all price tables, scripts, FAQs, peak dates, and RBAC/security rules out of prompt into Layer-0 EAIS code or Layer-2 Workspace RAG docs. *(Master template + 6 industry blueprints in `references/progressive-prompt-playbook.md` & `references/onboarding-templates.md` §2.)*
4. **Build `ConfigBundle` & Project Pack:** Copy `scripts/uat/project_pack.example.json` to `.uat/<project>_project_pack.json` (gitignored). Author 3–5 owner-approved `sql_templates` with Vietnamese accented + accent-free aliases and distinct distinguishing keywords (avoid ambiguous token overlap). Save draft (`PUT /v1/config/draft`) + `POST /v1/config/lint`.
5. **Owner Interview (`Q1–Q11`):** Resolve all blockers before publish. *(Full Q1–Q11 table in `references/onboarding-templates.md` §3.)*
6. **Pre-Handoff Verification Gate:**
   ```bash
   python3 scripts/uat/prompt_harness_lint.py --file <bot_system_prompt.txt>
   python3 scripts/uat/project_pack_lint.py --pack .uat/<project>_project_pack.json
   python3 scripts/uat/project_agent_uat.py --pack .uat/<project>_project_pack.json
   ```
   Test draft via `POST /v1/ask` with `X-EAIS-Use-Draft: true` as `admin`, then hand off to `.agents/skills/eais-ui-flow-qa/SKILL.md`. If failures repeat, evolve offline via `.agents/skills/eais-harness-evolver/SKILL.md`.
