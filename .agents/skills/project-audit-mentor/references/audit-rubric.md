# Project Audit Mentor — Deep Audit Rubrics & Refactoring Gates

Load this reference when logging findings into `<project>_audit_findings_report.md`, executing an Anti-Cosmetic Refactor, or planning a major cleanup/deletion wave.

## 1. The 4 Findings Buckets (Report Format)
1. **Đã tốt (Keep):** Strong deterministic invariants worth preserving.
2. **Logic / Architecture Issues:** Bugs, tight coupling, leaky boundaries, missing contracts.
3. **Slop, Quality, SOLID & Performance Radar:**
   - **Slop / Junk Code (DELETE):**
     - *Comment slop (99% of comments):* Restating names, long prose, historical/issue IDs (`F-031`, `R2-03`), band-aid notes (`// hack`, `// tạm thời`). Keep only compiler directives (`//go:build`, `//go:embed`).
     - *Dead/redundant code:* Unused vars/params, 1-line pass-through wrappers, legacy type aliases (`type Policy = policy.Policy`), stale `.md` files.
     - *Non-English identifiers:* All `.go` filenames, structs, functions, vars, and `Test*` names must be idiomatic English. Vietnamese is allowed ONLY in user-facing messages/errors and Vietnamese tenant YAML packs.
   - **Implicit & Ugly:** Silent fallbacks, god files (>350–400 lines), magic strings/numbers.
   - **SOLID Violations:** SRP mixing, OCP `switch`/`if` chains instead of Strategy/Registry DI, DIP concrete infra coupling, mutable global state.
   - **Big-O & Systems Smells (5 Principles):**
     1. *Shift Work in Time:* Hoist `O(n²)` loops and regex/replacer/index rebuilds out of hot paths into precompiled `O(1)` maps/indexes.
     2. *Reduce Cardinality Early:* Run cheap deterministic gates before retrieval or LLM calls.
     3. *Hardware Sympathy:* Keyset pagination `(created_at, id)` over deep `OFFSET`; streaming I/O for large blobs; pre-allocate slices.
     4. *Batching & Coalescing:* Eliminate N+1 queries; coalesce hot cache misses with `singleflight`.
     5. *Exactness Boundary:* Keep `*big.Rat` for financial/truth math; reserve HNSW/RRF/Bloom strictly for candidate retrieval.
   - **Dev/Prod Feature Divergence:** Maintain ONE single production code path; vary only DSNs, secrets, issuers, TTLs, and log verbosity via ENV.
4. **Inverse Pyramid of Corrections (Push Rules UP):**
   - **Tier 1 (Design/Types):** Make illegal states/imports unrepresentable at compile time.
   - **Tier 2 (Static/AST Gates):** Turn recurring review feedback into failing lint/arch tests with actionable fix messages, then delete the prose rule.
   - **Tier 3 (Runtime/Property/Mutation Proof):** CLI checks, property/mutation tests, verification artifacts.
   - **Tier 4 (Thin Prose):** Last resort for judgment-dependent guidance only.

## 2. Anti-Cosmetic Refactoring Gate (Zero Band-Aid Patches)
Splitting a 600-line file into two 300-line files or deleting comments **without improving logic, data structures, Big-O, or interfaces** is an **Incomplete Audit**. Every package/Phase refactor must prove concrete `Before → After` upgrades across:
1. **Algorithms & Big-O:** Replace `O(n²)` / hot-path allocations with precompiled `O(1)` lookup maps or single-pass scans.
2. **SOLID / DI:** Replace `switch`/`if-else` chains with Strategy/Registry; keep domain layers decoupled from infra/SQL/HTTP.
3. **Illegal States Unrepresentable:** Replace floating strings/booleans with typed enums, validated constructors, or immutable structs.
4. **Zero Slop & 100% English Identifiers:** Including all `Test*` function names.

## 3. Standard Turn Format (During a Step Audit)
1. **Step Title & Feature Map** (1-line business goal + exact files + 1 CLI verify command).
2. **BA & System Architect Story Walkthrough** (plain-language flow with real sample data e.g. user Nguyễn Văn A / `PRJ-A`, inline Go-term translations).
3. **Code Reading Map & Debug Checkpoints** (2–3 ordered files to open + 1–2 `*_test.go:line` breakpoints + 1 CLI command).
4. **Findings Logged Note** (confirm 4 buckets appended to `<project>_audit_findings_report.md`).
5. **Gate Prompt** (pause for questions or confirmation before moving on).

## 4. Repo Topology, Cohesion & Deletion Gate
- **Canonical English Layers:** `pkg/` · `core/` · `data/` · `intelligence/` · `reliability/` · `execution/` · `observability/` · `internal/store/` + `db/migrations/` · `cmd/eais/` · `evals/` · `scripts/`.
- **Consolidate (DRY) vs Split (SRP):** Centralize shared decoders/normalizers/registries; split any production file >350 lines mixing ≥2 responsibilities.
- **3-Point Deletion Gate (Never equate `0 external callers` with dead code):**
  1. Check intra-package callers.
  2. Check adjacent HTTP routes, PG tables/stores, or UI tabs waiting to wire it.
  3. Classify explicitly as **Live**, **Unwired Building Block** (keep or wire), or **Duplicate/Obsolete** (extract unique value, then delete).
- **Anti-Slop Structural Gates:**
  - *No Test-File Explosion:* Append regression cases to `<feature>_test.go` as table-driven tests; never spawn per-ticket `*_test.go` files.
  - *No Binaries in Data Dirs:* Keep `package main` CLIs strictly in `cmd/` or dedicated tool dirs, never in fixture/doc directories.
  - *Immutable Migration History:* Never rename production-applied SQL migrations; enforce naming from the next migration number onward.
