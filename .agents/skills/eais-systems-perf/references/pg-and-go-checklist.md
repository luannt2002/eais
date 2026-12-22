# EAIS Systems Performance — PostgreSQL & Go Hot-Path Checklist

## 1. PostgreSQL & SQL Layer (`internal/store/pg/`, `db/migrations/`)
- **Keyset Pagination over Deep `OFFSET`:** Paginate audit logs, traces, consents, and approvals with `(created_at, id) < ($1, $2) ORDER BY created_at DESC, id DESC LIMIT $3` backed by composite index `(tenant_id, created_at DESC, id DESC)`.
- **Covering Indexes (`INCLUDE`):** For hot read queries needing 2–3 summary columns, use `CREATE INDEX ... ON tbl (tenant_id, key_col) INCLUDE (col1, col2)` for Index-Only Scans.
- **Tenant Isolation First:** Every composite index on a multi-tenant table MUST lead with `tenant_id` (matching PostgreSQL `FORCE RLS`).
- **Idempotent Upserts:** Use content-addressed or keyed `ON CONFLICT DO UPDATE` (never wipe-and-reload unrelated tenant rows).

## 2. Go Backend & Concurrency (`core/`, `internal/httpapi/`, `internal/runtime/`, `intelligence/`)
- **Hot-Path Allocations:** Run `go test -bench=. -benchmem ./<pkg>/...` before and after editing tight loops; target `O(1)` allocs/op.
- **Clone Shared Cache Outputs:** When `singleflight` or `RetrievalCache` shares results across goroutines, return cloned slices (`cloneEvidenceSlice`) to prevent data races.
- **Bounded Context & Timeouts:** Every external call (PG, HTTP egress, LLM, URL sync) MUST carry a bounded `context.Context` and explicit `io.LimitReader` cap.
- **Verify:** Always run `./scripts/ci/verify.sh --fast` plus package benchmarks before declaring an optimization complete.
