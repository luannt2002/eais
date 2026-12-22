---
name: eais-systems-perf
description: >-
  Production systems optimization playbook for EAIS across PostgreSQL/SQL, Go backend hot paths,
  concurrency coalescing, and multi-stage Search/RAG funnels. Use when optimizing latency, RAM/GC
  allocations, database queries, caching, or designing high-throughput pipelines in EAIS.
---

# EAIS Systems Performance Playbook — Progressive Disclosure Router

> Optimize **measured bottlenecks only**. Every optimization MUST prove **Before → After** via `go test -bench=... -benchmem`, `EXPLAIN (ANALYZE, BUFFERS)`, or concurrency tests.

## 5 Immutable Systems Invariants
1. **Shift Work in Time:** Precompile lookup maps, `*big.Rat` bounds, `strings.NewReplacer`, and compiled tenant runtimes at init/load/write time — NEVER per HTTP request.
2. **Reduce Cardinality Early (Multi-Stage Funnel):** Order every pipeline strictly cheapest → most expensive: `0% LLM deterministic gates/RBAC/cache` → `BM25/HNSW/RRF top-K` → `Rerank/S8 LLM/S9 verify`.
3. **Hardware Sympathy:** Avoid `strings.Split` & per-element `strconv.FormatFloat` in tight loops (use pre-sized `[]byte` + `strconv.AppendFloat`); stream large uploads (`io.LimitReader`); always reset `sync.Pool` objects before `Put`.
4. **Exactness Boundary:** Keep `100%` exact `*big.Rat`, RBAC/RLS, S9 fidelity, and SHA-256 audit chains; reserve HNSW/RRF/Bloom strictly for candidate retrieval or early reject.
5. **Coalesce & Batch:** Use `singleflight` on hot cache misses/rebuilds (`draftAppCache`, `RetrievalFlight`, JWKS), `runtime.KeyedMutex` per tenant, and batched `ANY($1)` / `ON CONFLICT DO UPDATE` (zero N+1).

## On-Demand Reference
Load `.agents/skills/eais-systems-perf/references/pg-and-go-checklist.md` ONLY when tuning PostgreSQL indexes/keyset pagination or Go hot-path allocations/cloning.
