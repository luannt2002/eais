---
name: eais-project-onboarding
description: End-to-end onboarding harness, system prompt, and configuration protocol for plugging a new customer, tenant, workspace, or bot into EAIS (RAG documents, PostgreSQL/MySQL/MongoDB read-only SQL, tabular Quarantine, or Hybrid). Use when onboarding a new tenant/workspace/bot, turning uploaded client docs/schemas into a ready-to-run harness + system prompt + config bundle, or before writing any project pack. Never hardcodes project logic in Go.
---

# EAIS Tenant & Workspace Bot Onboarding — Harness, System Prompt & Config Blueprint

## 1. Core Principle: 1 Locked Engine, N Declarative Harnesses
Never hardcode tenant slugs, industry vocabulary, table names, or DB dialect branches in Go. Separate **Locked Core** from **Soft Customer Harness**:

| Locked Core (Never edit per customer) | Customer / Workspace Harness (Declarative per tenant/bot) |
|---|---|
| `core/auth`, `core/policy`, `pkg/sqlguard`, `pkg/guardrails`, `reliability/validation`, `execution/dataguard` | Tenant `ConfigBundle` (`PUT /v1/config`), Bot System Prompt (`instructions`), Workspace RBAC & CRUD ceiling |
| `data/ingestion` (`*big.Rat`, dedupe, Quarantine) & `intelligence/rag` (BiTemporal + hybrid retrieval) | `sources.yaml` + `entities.json` (tabular Quarantine) OR `/v1/ingest/upload` (RAG docs with `valid_from`/`valid_to`) |
| `execution/nl2sql` (weighted accent-folded template matcher + ambiguity guard) | Project Pack (`scripts/uat/project_pack.example.json`) + 3–5 owner-approved `sql_templates` |

## 2. Step-by-Step Zero-Rework Onboarding Workflow (From Uploaded Client Files/Schemas)

### Step 1 — Classify Bot Mode & Ingestion Lane (Do Not Mix Lanes)
Inspect the client's uploaded files/requirements and lock the exact mode before writing config:
- **`docs_only` (RAG Knowledge Bot):** Policies, SOPs, contracts, PDFs (text-layer), DOCX/MD/XLSX. Ingest via `IngestPage` (`POST /v1/ingest/upload`) with BiTemporal dates (`valid_from`, `valid_to`).
- **`sql_only` (Project DB Agent):** Live read-only reporting on PostgreSQL (Pilot) or MySQL/MongoDB (v1.1). Configure Vault read-only connection + `allowed_tables` + `sql_templates`.
- **`tabular_quarantine` (Reconcile / Financial CSV/XLSX):** Strict `*big.Rat` money/quantity summing with duplicate/dirty-row Quarantine. **Must** define `sources.yaml` + `entities.json` + `metrics.json` and ingest via `POST /v1/ingest` (do NOT confuse with `/v1/ingest/upload`).
- **`hybrid` (RAG + DB):** Combines both lanes with explicit routing boundaries in the pack.

### Step 2 — Audit the 6 EAIS Core Defaults for New Industries / Non-VN Tenants
`POST /v1/tenants` initializes defaults tuned for Vietnamese enterprises. Explicitly confirm or override each item in the tenant's `ConfigBundle` during onboarding so zero rework is needed later:
1. **Timezone & DLP (`internal/httpapi/handlers_tenants.go`):** Defaults to `Asia/Ho_Chi_Minh` and `dlp_profile: "vn_standard"`. Override `timezone` / `dlp_profile` (`vn_standard` | `strict` | `off`) + custom DLP rules if onboarding a non-VN domain.
2. **Default Role Names:** Defaults include `admin`, `approver`, `auditor`, `director` (`plugins/reconcile/types.go` uses `director`). Map the customer's real org roles + numeric `level` + `scope` (`all` | `attribute`) explicitly in `roles`.
3. **WorkingBrief Slots (`execution/brief/service.go`):** Built-in extractor captures `time_range` and `amount_vnd` (behind `EAIS_ENABLE_WORKING_BRIEF=true`). Keep disabled unless the bot needs multi-turn budget/date memory.
4. **Currency & Units (`data/ingestion/conformer.go`):** Automatic VND shorthand fallback (`1.250.000 đ`, `1,25tr`, `1250k`) activates when metric unit is `VND`. For non-VND metrics (`USD`, `kg`, `L`, `SKU`), declare exact unit aliases in `units.json`.
5. **Quota & Fail-Closed (`internal/httpapi/quota_gate.go`):** Always set `extra.quota` (`monthly_quota`, `daily_token_limit`) in `ConfigBundle` and require `EAIS_QUOTA_FAIL_CLOSED=true` in production ENV.
6. **Language:** Default HTTP/UI errors are Vietnamese; match the bot's `instructions` language to the customer's users.

### Step 3 — Author the Bot System Prompt (`c1` Soft Layer Only)
Write a concise, deterministic `instructions` prompt (never put security/RBAC rules in prose — those belong in `c2` Guardrails). Use this 5-block template:
1. **Identity & Scope:** Exact workspace role, domain, and what topics are strictly in-scope vs out-of-scope.
2. **Groundedness & Refusal Contract:** Answer ONLY from retrieved evidence or executed SQL results; state missing data explicitly when evidence is insufficient; never invent numbers or extrapolate beyond `valid_to`.
3. **Domain Glossary & Disambiguation:** Map client acronyms, Vietnamese accented/accent-free terms, and entity aliases to canonical names.
4. **Answer & Citation Format:** Concise business Vietnamese (or target language), exact unit formatting, inline source/date citation, and table format for multi-row comparisons.
5. **Clarification Protocol:** When a question is ambiguous across two metrics/entities (e.g., revenue vs expense), ask 1 short clarifying question naming the exact options instead of guessing.

### Step 4 — Build the Ready-to-Apply Config Bundle & Project Pack
1. **Tenant `ConfigBundle` (`core/tenant/overlay/overlay.go`):**
   - Set `instructions`, `temperature` (default `0.0`–`0.2` for factual enterprise bots), `max_tokens`, `answer_model: true`, `dlp_profile`, `knowledge_fallback_min_cover`, `capabilities`, and `extra.quota` (`monthly_quota`, `daily_token_limit`).
   - Save first to draft (`PUT /v1/config/draft`) and validate with `POST /v1/config/lint` (0% LLM lint) before publishing (`POST /v1/config/publish`).
2. **DB Project Pack (if `sql_only` or `hybrid`):**
   - Copy `scripts/uat/project_pack.example.json` to `.uat/<project>_project_pack.json` (gitignored; never commit real packs or raw DSNs).
   - Identify schema topology: physical tables (`information_schema`, max ~15 tables) OR generic/seed CRM (`JSONB`/`EAV` via `execution/dataguard/metadata_generic.go`).
   - Author **3–5 owner-approved `sql_templates`** with both Vietnamese accented + accent-free aliases and **distinct distinguishing keywords** (avoid identical non-stopword token overlap between competing reports like revenue vs expense).
   - Declare `sensitive_columns`, `row_scope` filter column (e.g., branch/org unit), and `write_policy` (`read_only` or `templated_with_approval`).

### Step 5 — Mandatory Owner Interview (Q1–Q11)
| Q | Ask the Customer / Owner |
|---|---|
| Q1 | Tenant & Workspace slug + Bot mode (`docs_only` \| `sql_only` \| `tabular_quarantine` \| `hybrid`) + DB Engine. |
| Q2 | Read-only DB connection via Vault UI or `dsn_env` (never paste raw DSNs in chat/git). |
| Q3 | Schema mode: physical tables (max ~15) OR generic/seed CRM (`modules`/`fields` metadata + discriminator + JSONB/EAV). |
| Q4 | Main entity lookup: table/module, id, display label, and disambiguation fields. |
| Q5 | Fixed business filters (active records, soft-delete `deleted_at IS NULL`, valid status codes). |
| Q6 | Mandatory clarification slots (entity, time range, branch/channel). |
| Q7 | Domain glossary & enum/status code dictionary (including Vietnamese abbreviations). |
| Q8 | 3–5 recurring top reports with owner-approved queries (`sql_templates`) and distinct aliases. |
| Q9 | 2 Golden acceptance cases: 1 must-answer factual query + 1 out-of-scope / forbidden query (must block). |
| Q10 | Sensitive columns/PII fields to strip from prompt, trace, and output + `dlp_profile` choice. |
| Q11 | RBAC matrix: roles, `row_scope` boundaries, workspace CRUD ceiling, and `write_policy` (`read_only` vs 4-eyes HITL). |

### Step 6 — Pre-Handoff Verification Gate (Run Before Giving to Users)
1. **Lint Pack:** `python3 scripts/uat/project_pack_lint.py --pack .uat/<project>_project_pack.json` -> `blockers=0`.
2. **Dry-Run Draft:** Test the draft bundle as `admin` via `POST /v1/ask` with `X-EAIS-Use-Draft: true` before publishing.
3. **DB Agent UAT (if SQL):** `python3 scripts/uat/project_agent_uat.py --pack .uat/<project>_project_pack.json` (dry-run first, then `--execute-live-db`).
4. **UI & Security Smoke:** Hand off to `.agents/skills/eais-ui-flow-qa/SKILL.md` (verify citations, SSE, PII masking in `TraceXRayDrawer` `"JSON gốc"`, and `staff` RBAC isolation).
5. **Offline Evolution (only if recurring failures occur):** Follow `.agents/skills/eais-harness-evolver/SKILL.md` (`Propose -> Probe -> Compose -> Reflect`).
