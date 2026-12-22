# EAIS Onboarding Reference — Core Defaults, System Prompt Template & Q1–Q11

## 1. Six EAIS Core Defaults to Confirm / Override for New Industries
1. **Timezone & DLP (`internal/httpapi/handlers_tenants.go`, `internal/httpapi/server.go`):** Defaults to `Asia/Ho_Chi_Minh` and `dlp_profile: "vn_standard"`. Override `timezone` / `dlp_profile` (`vn_standard` | `strict` | `off`) + custom DLP rules for non-VN domains.
2. **Default Role Names (`internal/httpapi/handlers_tenants.go`, `plugins/reconcile/types.go`):** Defaults include `admin`, `approver`, `auditor`, `director`. Map real org roles + numeric `level` + `scope` (`all` | `attribute`) in `roles`.
3. **WorkingBrief Slots (`execution/brief/service.go`):** Built-in extractor captures `time_range` and `amount_vnd` (behind `EAIS_ENABLE_WORKING_BRIEF=true`). Keep disabled unless multi-turn budget/date memory is needed.
4. **Currency & Units (`data/ingestion/conformer.go`):** Automatic VND shorthand fallback (`1.250.000 đ`, `1,25tr`, `1250k`) runs when metric unit is `VND`. For non-VND metrics (`USD`, `kg`, `L`, `SKU`), declare exact aliases in `units.json`.
5. **Quota & Fail-Closed (`internal/httpapi/quota_gate.go`, `core/tenant/overlay/overlay.go`):** Always set `extra.quota` (`monthly_quota`, `daily_token_limit`) in `ConfigBundle` and require `EAIS_QUOTA_FAIL_CLOSED=true` in prod ENV.
6. **Language:** Default HTTP/UI errors are Vietnamese; align `instructions` to the customer's language.

## 2. Five-Block Bot System Prompt Template (`c1` Soft Layer)
1. **Identity & Scope:** Exact workspace role, domain, and what topics are strictly in-scope vs out-of-scope.
2. **Groundedness & Refusal Contract:** Answer ONLY from retrieved evidence or executed SQL results; state missing data explicitly when evidence is insufficient; never invent numbers or extrapolate beyond `valid_to`.
3. **Domain Glossary & Disambiguation:** Map client acronyms, Vietnamese accented/accent-free terms, and entity aliases to canonical names.
4. **Answer & Citation Format:** Concise business Vietnamese (or target language), exact unit formatting, inline source/date citation, and table format for multi-row comparisons.
5. **Clarification Protocol:** When a question is ambiguous across competing metrics/entities (e.g., revenue vs expense), ask 1 short clarifying question naming the exact options instead of guessing.

## 3. Mandatory Owner Interview Questions (Q1–Q11)
| Q | Ask the Customer / Owner |
|---|---|
| Q1 | Tenant & Workspace slug + Bot mode (`docs_only` \| `sql_only` \| `tabular_quarantine` \| `hybrid`) + DB Engine. |
| Q2 | Read-only DB connection via Vault UI or `dsn_env` (never paste raw DSNs in chat/git). |
| Q3 | Schema mode: physical tables (max ~15) OR generic/seed CRM (`modules`/`fields` metadata + discriminator + JSONB/EAV via `execution/dataguard/metadata_generic.go`). |
| Q4 | Main entity lookup: table/module, id, display label, and disambiguation fields. |
| Q5 | Fixed business filters (active records, soft-delete `deleted_at IS NULL`, valid status codes). |
| Q6 | Mandatory clarification slots (entity, time range, branch/channel). |
| Q7 | Domain glossary & enum/status code dictionary (including Vietnamese abbreviations). |
| Q8 | 3–5 recurring top reports with owner-approved queries (`sql_templates`) and distinct aliases. |
| Q9 | 2 Golden acceptance cases: 1 must-answer factual query + 1 out-of-scope / forbidden query (must block). |
| Q10 | Sensitive columns/PII fields to strip from prompt, trace, and output + `dlp_profile` choice. |
| Q11 | RBAC matrix: roles, `row_scope` boundaries, workspace CRUD ceiling, and `write_policy` (`read_only` vs 4-eyes HITL). |
