---
name: eais-systems-perf
description: >-
  Production systems optimization playbook for EAIS across PostgreSQL/SQL, Go backend hot paths,
  concurrency coalescing, and multi-stage Search/RAG funnels. Use when optimizing latency, RAM/GC
  allocations, database queries, caching, or designing high-throughput pipelines in EAIS.
---

# EAIS Systems Performance & Scalability Playbook

> Optimize **measured bottlenecks only**. Every optimization MUST prove **Before -> After** via `go test -bench=... -benchmem`, `EXPLAIN (ANALYZE, BUFFERS)`, or concurrency tests — never add speculative complexity.

---

## 1. The 5 Immutable Systems Invariants

1. **Shift Work in Time (Build/Write-time over Read-time):**
   - Precompile lookup maps, `*big.Rat` bounds, `strings.NewReplacer`, Trie/Aho-Corasick automatons, and `validation.CompileLeakBaseline` at init, pack-load, or write time — NEVER per HTTP request.
   - Cache compiled tenant/draft runtimes keyed by `(tenant_id, version_or_updated_at)` and invalidate explicitly on write/publish/rollback.
2. **Reduce Cardinality Early (Multi-Stage Funnel):**
   - Order every pipeline strictly from cheapest to most expensive:
     1. **Nanosecond / 0% LLM:** Deterministic policy, RBAC/RLS scope, regex/prefix routing, Bloom/cache hit, exact truth lookup.
     2. **Millisecond / Cheap:** `RetrievalCache` + `RetrievalFlight`, BM25 / Inverted Index, HNSW + RRF candidate retrieval (`top-K` 10–50).
     3. **Second / Expensive:** Reranker, S8 LLM synthesis, S9 deterministic verification (`*big.Rat`, DLP, PromptLeak).
3. **Hardware Sympathy (Sequential I/O, Cache Locality, Zero-Alloc Hot Paths):**
   - Avoid `strings.Split` and per-element `strconv.FormatFloat` in tight loops (e.g., 1536-dim vector formatting/parsing). Prefer pre-sized `[]byte` + `strconv.AppendFloat` and linear `strings.IndexByte` scans.
   - Use `sync.Pool` only on proven GC-heavy hot paths, and ALWAYS reset state before `Put` to prevent cross-tenant data leaks.
   - Stream large uploads/exports (`io.LimitReader`, bounded chunks) instead of buffering unbounded blobs in RAM.
4. **Exactness Boundary (Scale vs. Precision):**
   - Keep **100% exact** arithmetic (`*big.Rat`) and strict deterministic gates for financial truth, RBAC/RLS, S9 Numeric Fidelity, and SHA-256 audit chains.
   - Allow approximate/compressed structures (HNSW, quantization, RRF, Bloom filters) **strictly** for candidate retrieval or early rejection.
5. **Coalesce & Batch (Zero N+1, Zero Cache Stampede):**
   - Use `golang.org/x/sync/singleflight` on every hot cache miss or runtime recompilation (`draftAppCache`, `RetrievalFlight`, JWKS refresh) so $N$ concurrent misses execute **1** backend load.
   - Serialize per-tenant mutating operations with `runtime.KeyedMutex` (never a global lock across tenants).
   - Eliminate N+1 SQL queries with batched `ANY($1)` / `IN (...)` lookups and idempotent `INSERT ... ON CONFLICT DO UPDATE`.

---

## 2. Layer-by-Layer EAIS Checklist

### A. PostgreSQL & SQL Layer (`platform/pgstore/`, `db/migrations/`)
- **Keyset Pagination over Deep `OFFSET`:** Paginate audit logs, traces, consents, and approvals with `(created_at, id) < ($1, $2) ORDER BY created_at DESC, id DESC LIMIT $3` backed by a matching composite index `(tenant_id, created_at DESC, id DESC)`.
- **Covering Indexes (`INCLUDE`):** For hot read queries that only need 2–3 summary columns, use `CREATE INDEX ... ON tbl (tenant_id, key_col) INCLUDE (col1, col2)` for Index-Only Scans.
- **Tenant Isolation First:** Every composite index on a multi-tenant table MUST lead with `tenant_id` (aligning with PostgreSQL `FORCE RLS` predicates).
- **Idempotent Upserts:** Use content-addressed or keyed `ON CONFLICT DO UPDATE` (never wipe-and-reload unrelated tenant rows on single-document upload).

### B. Go Backend & Concurrency (`core/`, `internal/httpapi/`, `internal/runtime/`, `intelligence/`)
- **Hot-Path Allocations:** Run `go test -bench=. -benchmem ./<pkg>/...` before and after editing hot loops; target `O(1)` allocs/op.
- **Clone Shared Cache Outputs:** When `singleflight` or `RetrievalCache` shares results across goroutines, return cloned slices (`cloneEvidenceSlice`) so callers cannot race or mutate cached entries.
- **Bounded Context & Timeouts:** Every external call (PG, HTTP egress, LLM, URL sync) MUST carry a bounded `context.Context` and explicit `io.LimitReader` cap.

### C. Clean Architecture & Hygiene Invariants
- Zero versioned, tier, phase, wave, or patch filenames (`*_v1*`, `*_tier1*`, `*_phase1*`, `*_fix*`).
- Zero hardcoded tenant/customer/company/external-project names anywhere in shared code, tests, or UI.
- Production `.go` files strictly `<= 350` lines; zero comment slop.
- Always run `./scripts/ci/verify.sh --fast` and package benchmarks/tests before declaring an optimization complete.
