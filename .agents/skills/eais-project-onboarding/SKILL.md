---
name: eais-project-onboarding
description: Interview-and-discover protocol for plugging a new project, tenant, workspace or bot into the EAIS database agent. Use when a project database must be connected, when asked what information is needed to build the harness, or before writing any project pack. Produces a declarative project pack, lints it for missing answers, and proves it with the generic UAT runner. Never hardcodes project logic in Go.
---

# EAIS Project Onboarding — From "Unknown Project" to a Verified Project Pack

## 1. Principle: shared engine, per-project declarative pack
| Shared in code (never edit per project) | Owned by the project (only in the pack and the database) |
|---|---|
| `execution/sqlguard/` (SQLGuard, schema linking, date resolver, multi-step plan, templates) | `tenant`, `dsn_env` name, `allowed_tables` |
| `platform/pgstore/schema_introspect.go` (live schema, foreign keys, read-only runner) | `entity_lookup`, `business_rules`, `enum_values` |
| `POST /v1/tools/sql/{introspect,plan,generate,validate}` and `/v1/tools/sql/templates` | `sql_templates`, `sql_smoke_queries`, `write_policy` |

If a requirement seems to need a Go change for one project, stop: it belongs in the pack.

## 2. Protocol (run in order; do not skip)
1. **Copy the template:** `scripts/uat/project_pack.example.json` to `.uat/<project>_project_pack.json` (the `.uat/` directory is gitignored; never commit a real pack or any secret).
2. **Discover, do not guess:** with a read-only role exposed through an environment variable, call `POST /v1/tools/sql/introspect` for the candidate tables. Read real columns and foreign keys before asking questions.
3. **Interview the owner:** run `python3 scripts/uat/project_pack_lint.py --pack .uat/<project>_project_pack.json`. Every `BLOCKER` line is a concrete question (Q1 to Q11). Ask them verbatim, record the answer in the pack, rerun until `blockers=0`.
4. **Confirm what stays fixed:** join keys, status codes, soft-delete columns, and the definition of each business term (for example what counts as a new user). Extra auxiliary columns may change; these backbone facts must not.
5. **Collect 3 to 5 verified SQL examples** from the person who owns the numbers. Put them in `sql_templates` with `human_logic_template` so a non-engineer can read the logic.
6. **Prove it:** `python3 scripts/uat/project_agent_uat.py --pack .uat/<project>_project_pack.json` (dry run first; add `--execute-live-db` only after the owner confirms the read-only role).
7. **Record decisions** (what was asked, who answered, date) in the pack under a `decisions` list; this is the audit trail for why a definition exists.

## 3. Mandatory interview questions (mirrors the lint)
| Q | Ask the owner |
|---|---|
| Q1 | Tenant or workspace slug for this project. |
| Q2 | Name of the environment variable holding a SELECT-only connection (never paste the connection string). |
| Q3 | The core business tables (about 15 at most) the agent may read. |
| Q4 | The main entity users mention by name: table, id column, name column, and which columns disambiguate duplicates (phone, channel). |
| Q5 | Fixed business definitions and filters (new user, active, deleted, valid status). |
| Q6 | Which details must always be asked back (which entity, which time range, which channel). |
| Q7 | Meaning of coded status and type columns. |
| Q8 | The 3 to 5 most requested reports with owner-approved SQL. |
| Q9 | One valid example that must pass and one forbidden example that must be blocked. |
| Q10 | Sensitive columns to remove from every answer. |
| Q11 | Read only, or writes through parameterized templates with four-eyes approval. Delete is always forbidden. |

## 4. Multi-step behavior every project inherits
1. Missing required slot returns `needs_clarification` with closed options.
2. Duplicate entity names return `needs_disambiguation` with candidates (id, label, phone or channel).
3. Dates are computed by code in the Asia/Ho_Chi_Minh timezone, never by the model.
4. The answer always carries both views: plain-language logic and the exact SQL, plus an audit id.
5. A confirmed run is saved as a template and reused with new entity and date parameters.

## 5. Trust checklist before declaring a project ready
- `project_pack_lint.py` reports `blockers=0`.
- `project_agent_uat.py` passes, including the SQL injection parameter block and a valid audit chain.
- The database role is not superuser and cannot bypass row security (the engine rejects it).
- At least one question set written by the project owner (not generated) is locked as the golden benchmark, then run with `scripts/uat/prod_suite.py`.
