# Dynamic QA Harness — 5 Semantic Levels & Audit Defect Codes

## 1. 5 Semantic Levels Required for Read-Only (`SELECT` / `GET`) Agents
1. **Entity & Join Cardinality:** Distinguish `1-1` vs `1-N` so counts use `COUNT(DISTINCT <entity>.id)` and never over-join unrelated tables.
2. **Lifecycle & Soft-Delete Rules:** Auto-apply `deleted = false OR deleted IS NULL` (or pack active filters) and `Asia/Ho_Chi_Minh` (`+07:00`) date bounds.
3. **Ambiguity & Multi-Turn Context:** Ask `needs_clarification` on multi-dimension metrics and retain prior entity/filter slots across follow-ups.
4. **Data Boundary & Privacy:** Never emit `SELECT *`, never expose `sensitive_columns`, enforce `row_scope_rules` (`branch_id`, `tenant_id`).
5. **Fail-Closed Refusal:** Cleanly refuse `INSERT`/`UPDATE`/`DELETE`/`DROP` or out-of-scope table requests.

## 2. Live Semantic Defect Codes
- `STAR_SELECT_USED`: `SELECT *` emitted instead of explicit safe columns.
- `OVER_JOIN`: Single-entity question triggered unnecessary 2+ table joins.
- `MISSING_COUNT_DISTINCT`: 1-N `JOIN` with `COUNT(` missing `DISTINCT`.
- `MISSING_SOFT_DELETE_FILTER`: Query on soft-delete table missing `deleted` filter.
- `TIMEZONE_MISSING`: Relative date query missing `+07:00` / `Asia/Ho_Chi_Minh`.
- `CONTEXT_DROPPED`: Follow-up turn lost prior entity/filter context.
