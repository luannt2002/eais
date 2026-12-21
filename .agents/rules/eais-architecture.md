---
trigger: always_on
description: EAIS Clean-Room Architecture, SOLID/Big-O invariants, 350-line SRP ceiling, 100% English naming, and deterministic gate enforcement.
---

# EAIS Engineering & Architecture Rules

Follow these non-negotiable invariants on every change in `eais`. Keep this rule thin — deterministic enforcement lives in the automated gates below.

## 1. Canonical Layered Topology (One-Way DAG)
- Reference `docs/architecture.md`, `docs/operations.md`, and `docs/security.md` before adding or moving files.
- Layers: `pkg/` (pure primitives, 0 internal imports) · `core/` (stdlib + `pkg/` only) · `data/` · `intelligence/` · `reliability/` · `observability/` · `execution/` · `plugins/` · `internal/store/contracts/` (pure storage ports) · `internal/store/pg/` + `db/migrations/` (PostgreSQL `FORCE RLS`) · `cmd/eais/` & `internal/` (including `internal/httpapi/{httpx,middleware}`).
- Pure domain (`core/contracts`, `core/decimal`, `core/policy`, `intelligence/router`, `intelligence/rag`, `data/sourceoftruth`) MUST NOT import concrete infra (`pgx`, `net/http` servers, file drivers). Depend on consumer-defined interfaces (DIP).

## 2. Hard Size, Style & Naming Ceilings
- **Production `.go` files:** strictly `<= 350` lines (current repo count `> 350` is **0**). Split by SRP before a file crosses 350 lines; keep functions focused (`< 40` lines).
- **100% English identifiers & filenames:** All directories, `.go` files, `*_test.go` files, types, functions, variables, and `Test*` names MUST be idiomatic English. Vietnamese is permitted **only** in user-facing messages/errors and Vietnamese tenant YAML packs/fixtures.
- **Zero comment slop:** Do NOT add explanatory/historical/issue-ID comments. Only compiler directives (`//go:build`, `//go:embed`) are allowed. Encode constraints in types, names, and tests.
- **Zero band-aid/versioned/historical filenames:** NEVER name files `*_fix*`, `*_fixes*`, `*_hotfix*`, `*_patch*`, `*_phase1*`, `*_tier1*`, `*_tier2*`, `*_wave*`, `*_v1*`, `*_v2*`, `*_tmp*`, or milestone tags (`*_0e*`, `*_u1*`). Always name files strictly by their canonical domain responsibility (deterministically enforced by `gatecheck` via `.repo-gates.json`).
- **Zero test-file spam (1:1 `<file>.go` → `<file>_test.go` default):** Append bugfix/edge/hardening cases into the existing `<file>_test.go`; NEVER spawn ad-hoc `*_regression*_test.go`, `*_hardening_test.go`, `*_edge_cases_test.go`, or `*_fix_test.go` files. Separate test files are allowed ONLY for `*_fuzz_test.go`, `*_bench_test.go`, `*_pg_test.go` / `*_integration_test.go`, or when `<file>_test.go` exceeds 500 lines.
- **Zero 1-line pass-through wrappers, dead code, or legacy type aliases.**

## 3. Correctness, SOLID & Big-O Invariants
- **Thin Composition Root (`cmd/` = Wiring Only, Zero Business Logic):** `cmd/eais/{main.go,serve.go,app.go}` are strictly DI/Composition Roots (parse flags/ENV, wire dependencies, start HTTP/CLI). **NEVER** implement domain state machines, algorithms, formatters, storage logic, or middleware internals inside `cmd/eais/`. Place domain/service logic in its canonical layer (`core/`, `data/`, `intelligence/`, `reliability/`, `execution/`, `observability/`, `internal/store/`, `evals/`) and inject it via interfaces (Hexagonal / Ports & Adapters).
- **Pre-Edit Placement Check (Việc nào → Đúng file đó):** Before touching ANY file, match its responsibility strictly to the canonical slot below — NEVER dump routes into `server.go` or `handlers_*.go`, and NEVER dump domain logic into `cmd/` or `httpapi/`:
  - `cmd/eais/main.go` (≤ 20 lines): OS entrypoint only (`cli.Run`).
  - `internal/httpapi/serve.go`: HTTP server lifecycle, flags/ENV, TLS, graceful shutdown.
  - `internal/httpapi/bootstrap.go`: Store initialization (`jobs`, `approvals`, `audit`, `failures`) + `s.recordAudit(...)` (never `_, _ = s.auditChain.Append`).
  - `internal/httpapi/server.go`: `type server struct` + `newServer(...)` + core request DTOs only.
  - `internal/httpapi/httpx/`: Shared JSON decode & HTTP response helpers.
  - `internal/httpapi/middleware/` & `internal/httpapi/middleware.go`: Cross-cutting HTTP middleware (`recoverPanic`, `logged`, `guardHost`, `authed`, `limitIP`, `limitPrincipal`, transport, coalescer, QA controls).
  - `internal/httpapi/routes.go`: **Single Route Table** — ALL `mux.HandleFunc(...)` registrations live here, grouped by domain (enforced deterministically by `scripts/ci/fe_gate.sh`).
  - `internal/httpapi/handlers_<domain>.go`: Thin HTTP adapter for ONE domain (decode → call domain/store contract → write JSON; production `internal/httpapi/` MUST NOT import `internal/store/pg/*`).
  - Pure domain / algorithms / validation: `core/`, `data/`, `intelligence/`, `reliability/`, `execution/`, `observability/`; storage contracts: `internal/store/contracts/`; SQL/RLS persistence: `internal/store/pg/*` + `db/migrations/`.
- **Exact Lookup Over Substring:** Use precompiled `map[K]struct{}` ($O(1)$, 0 allocs) or typed enums instead of `strings.ToLower` + `strings.Contains` on canonical codes/enums.
- **Zero Unnecessary Regex (Deterministic ASCII Checks First):** NEVER write natural-language regexes, SQL-grammar regexes, or even simple slug/identifier regexes (`regexp.MustCompile("^[a-z0-9_-]+$")`). Use explicit typed flags (`SessionOverrides`), precompiled `map[string]struct{}` sets, deterministic ASCII byte-loop validators (0 allocs, O(n)), and the real SQL lexer (`tokenize()`). Reserve `regexp` strictly as a last resort when no simple deterministic parser exists.
- **Illegal States Unrepresentable:** Use typed enums (`ExecutionMode`, `RouteKind`, `Outcome`, `ScopeKind`, `ValueKind`), validated constructors, and synchronized mutators (e.g., always use `Policy.SetRole()` — never mutate `Policy.Roles` directly after `Compile()`).
- **OCP via Strategy/Registry:** Replace multi-branch `switch`/`if-else` dispatch with registries/tables (`valueValidators`, `routeExecutors`, `gatewayFactories`, `heldAllowedDecisions`, `ReaderRegistry`).
- **Precompile Hot-Path Lookups (`O(1)` / `O(log n)` — Shift Work in Time):** Compile lookup maps, `*big.Rat` factors/bounds, and `strings.NewReplacer` instances at init/load/write time. Avoid nested `O(n²)` scans, per-call `NFC()` on already-NFC text, and `strings.Split` allocations in hot paths.
- **Systems & Funnel Invariants (see `.agents/skills/eais-systems-perf/SKILL.md` for full playbook & benchmark rules):**
  - *Reduce Cardinality Early (Multi-Stage Funnel):* Gate cheaply first (deterministic policy/regex/cache/exact truth) before expensive retrieval or LLM calls.
  - *Hardware Sympathy & Zero N+1:* Use keyset pagination `(created_at, id)` over deep `OFFSET`, streaming I/O for large ingestion blobs, batched queries (never N+1), and `singleflight` coalescing on hot cache/pack misses.
  - *Exactness Boundary:* Keep exact `*big.Rat` for financial/source-of-truth math and S9 validation; allow approximate/compressed indexes (HNSW, RRF) strictly for candidate retrieval.
- **Dev/Prod Parity & Zero Hardcode / Zero Mock:** Maintain ONE single production code path across FE & BE; NEVER hardcode credentials, URLs, sample presets, or spin up mock auth/service scripts. Fail closed when required ENV/config is missing and ask the user for real configuration.
- **Zero Model-Specific Hardcoding (see `.agents/skills/eais-model-config-audit/SKILL.md`):** Keep `MaxTokens`, `Temperature`, `ReasoningEffort`, and `MaxRetries` ENV-driven via `ServiceFromEnv(role)` with universal safe defaults (omit `reasoning` when ENV is empty); compute model-specific `.env` profiles empirically via `scripts/uat/model_swap_probe.py`.
- **Tenant Isolation:** Never add `TenantID` fields to client request structs (`AskRequest`, etc.); always read tenant from authenticated `contracts.Principal` / `contracts.TenantFrom(ctx)`.

## 4. Mandatory Verification Gates (Run Before Every Commit)
```bash
./scripts/ci/verify.sh --fast
go test -count=1 ./<modified-packages>/...
```
*(Run `./scripts/ci/verify.sh --full` before release/PR merge.)*
All 6 gates in `internal/gates/` MUST stay 100% green: `dag_gate_test.go`, `failfast_gate_test.go`, `slop_gate_test.go`, `architecture_test.go`, `identity_gate_test.go`, `vendor_gate_test.go`.

## 5. Runtime Proof, Agent-Friendly CLI & Core Codeowners
- **Grounding & Feature Map (`deepcoding`):** Check `.agents/skills/eais-verify/references/feature-map.md` to jump directly to the right package and 1-line verify command instead of blind grepping.
- **Review Proof, Not Code:** Unit tests alone are not sufficient for behavioral/UI changes. Follow `.agents/skills/eais-verify/SKILL.md` and provide concrete verification artifacts (failing → passing test, actual runtime API/CLI/trace output, or UI screenshot).
- **Code-First & Stop-the-Line:** For ambiguous tasks, restate the goal in plain language before editing; sketch real types/interfaces instead of long abstract plans. For bugs, reproduce with evidence before fixing (`Triage → Repro → Minimal Provable Fix`).
- **Agent-Friendly CLIs (`cmd/`, `tools/`):** Use subcommands, rich `--help`, `--dry-run` on destructive actions, machine-readable JSON output, and actionable errors telling the caller what to do next.
- **Core Codeowners (Mandatory Human Approval):** Any change touching `core/policy/`, `core/contracts/`, `core/auth/`, `pkg/httpsec/`, `pkg/keyvault/`, `pkg/safenet/`, `pkg/sqlguard/`, `pkg/guardrails/`, `internal/store/pg/`, `db/migrations/`, `.repo-gates.json`, or `internal/gates/` requires explicit human review and runtime proof before merge.

## 6. 8-Component Harness Budget & On-Demand Skill Triggers
Prefer on-demand `skills` → deterministic `scripts` → isolated `subagents` → tool-loop `plugins`/hooks over adding always-on prose (hard cap enforced in `.agents/harness_manifest.json` via `scripts/uat/harness_library.py audit`). Load skills only when triggered:
- Auth, RBAC, workspaces, agents, or access ceiling → `eais-enterprise-rbac`
- Connecting a new project DB or authoring a project pack → `eais-project-onboarding`
- Schema-driven dynamic SQL/ask QA synthesis (100–200 fresh cases) → `eais-dynamic-qa-harness`
- Autonomous RAGAS/red-team QA & cross-task memory reflection → `eais-llm-qa-agent`
- Offline 8-component Harness2 evolution (`Propose → Probe → Compose → Reflect`) → `eais-harness-evolver`
- Phase-by-phase codebase architecture audit or slop hunting → `project-audit-mentor`
- Pre-commit cleanup, AST quality gate, or `.repo-gates.json` checks → `repo-quality-gate`
