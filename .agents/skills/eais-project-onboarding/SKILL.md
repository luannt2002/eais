---
name: eais-project-onboarding
description: Interview-and-discover protocol for plugging a new project, tenant, workspace or bot into the EAIS multi-DB agent (PostgreSQL, MySQL, MongoDB) including generic/seed CRM schemas (JSONB/EAV). Use when a project database must be connected, when asked what information is needed to build the harness, or before writing any project pack. Never hardcodes project logic in Go.
---

# EAIS Project Onboarding — Multi-DB & Generic/Seed CRM Protocol

## 1. Principle: 1 Core Engine (`execution/dataguard`), N Declarative Packs
Never hardcode tenant names, table names, CRM modules, or DB dialect `if/switch` branches in Go.

| Shared Core (Locked — never edit per project) | Project / Workspace Harness (Soft — declarative) |
|---|---|
| `execution/dataguard/driver.go` & `registry.go` (`DriverRegistry` for `postgres`, `mysql`, `mongodb`) | `engine` (`postgres` \| `mysql` \| `mongodb`), `dsn_env` / Vault connection, `allowed_tables` |
| `execution/dataguard/metadata_generic.go` (`GenericMetadataAdapter` compiling `JSONB`/`EAV`/`document` paths & module discriminators) | Generic CRM `modules` + `fields` + `relations` definitions (`GenericMetadataSnapshot`) |
| `execution/dataguard/harness_composer.go` (`BotHarnessComposer`: auto-selects dialect skill + `generic-metadata-crm` skill within prompt cap) | `system_prompt` (`c1`), verified `WorkspaceFacts` (`c3`), `tool_guidance` (`c4`), custom `skills` (`c6`) |
| `execution/sqlguard/` + 4-Eyes Approval + Audit Chain | `sql_templates` (`c7`), `write_policy` (`read_only` \| `templated_with_approval`), `sensitive_columns` |

## 2. Protocol (Run in Order; Do Not Skip)
1. **Identify Engine & Schema Topology First:**
   - **Engine (`c8` Plugin Driver):** `postgres` | `mysql` | `mongodb`.
   - **Schema Type:**
     - *Standard Physical Schema:* physical tables & columns via `information_schema` / collection sampling.
     - *Generic / Seed CRM Schema (JSONB / EAV / Shared Table):* physical tables are generic (e.g. `crm_records(id, module_code, data jsonb)`); real modules/fields live as seed/metadata rows. Wire a `GenericMetadataSource` into `dataguard.NewGenericMetadataAdapter(engine, source)` so `LogicalSchema` carries dialect-exact `PhysicalPath` and `DiscriminatorColumn='module_code'`!
2. **Copy the Template:** Copy `scripts/uat/project_pack.example.json` to `.uat/<project>_project_pack.json` (gitignored; never commit real packs or secrets).
3. **Discover, Do Not Guess:** Use a read-only credential (`rolsuper=false`, `rolbypassrls=false`) to introspect physical or generic metadata before writing rules. Anchor discovered facts as `"In this workspace..."` in `WorkspaceFacts` (`c3` Memory).
4. **Interview the Owner & Lint:**
   ```bash
   python3 scripts/uat/project_pack_lint.py --pack .uat/<project>_project_pack.json
   ```
   Resolve every `BLOCKER` (Q1–Q11) until `blockers=0`.
5. **Collect 3–5 Owner-Approved Templates (`c7` Scripts):** Store parameterized `sql_templates` (or MongoDB pipeline templates) with `human_logic_template` so 70–80% of recurring queries run deterministically with 0 LLM drift.
6. **Verify CRUD & 4-Eyes Boundary (`c2` Guardrails):**
   - `read_only` or `templated_with_approval` only; `delete` stays blocked unless explicitly enabled under 4-eyes HITL approval.
   - Bot CRUD rights can NEVER exceed the creator's Workspace CRUD ceiling (`Creation-Time` & `Runtime Intersection`).
7. **Prove with UAT & Evolve Offline:**
   - Run `python3 scripts/uat/project_agent_uat.py --pack .uat/<project>_project_pack.json` (dry-run first, then `--execute-live-db`).
   - If failures occur, run the offline evolution loop in `.agents/skills/eais-harness-evolver/SKILL.md` (`Propose → Probe → Compose → Reflect`).

## 3. Mandatory Interview Questions (Q1–Q11)
| Q | Ask the Owner |
|---|---|
| Q1 | Tenant & Workspace slug + DB Engine (`postgres` \| `mysql` \| `mongodb`). |
| Q2 | Read-only connection via Vault UI or `dsn_env` name (never paste raw DSNs in chat/git). |
| Q3 | Schema mode: physical tables (max ~15) OR generic/seed CRM (`modules`/`fields` metadata table + discriminator column + JSONB/EAV column). |
| Q4 | Main entity lookup: module/table, id, display label, and disambiguation fields (phone, email, channel). |
| Q5 | Fixed business rules & filters (active, soft-delete `deleted_at IS NULL`, valid status codes). |
| Q6 | Mandatory clarification slots (entity, time range, channel). |
| Q7 | Enum/status code dictionary. |
| Q8 | 3–5 top reports with owner-approved queries (`sql_templates`). |
| Q9 | 1 valid smoke query (must pass) + 1 forbidden query (must block). |
| Q10 | Sensitive columns/JSON keys to strip from both prompt and output. |
| Q11 | Write policy: `read_only` or `templated_with_approval` (4-eyes HITL). |
