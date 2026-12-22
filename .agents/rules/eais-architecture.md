# EAIS Architecture & Engineering Rules (Progressive Disclosure — Layer 0)

Keep this file thin: deterministic enforcement lives in `internal/gates/`, `.repo-gates.json`, and `scripts/ci/verify.sh`; deep procedures live in on-demand skills below.

## 1. Non-Negotiable Invariants
- **One-Way DAG:** `pkg/` (0 internal imports) → `core/` (stdlib+`pkg/` only) → `data/` → `intelligence/` → `reliability/` → `observability/` → `execution/` → `plugins/` → `internal/store/contracts/` → `internal/store/pg/` + `db/migrations/` (`FORCE RLS`) → `cmd/eais/` & `internal/` (`internal/httpapi/{httpx,middleware}`). Pure domain (`core/{contracts,decimal,policy}`, `intelligence/{router,rag}`, `data/sourceoftruth`) MUST NOT import concrete infra (`pgx`, `net/http` servers, file drivers).
- **Hard Ceilings:** Production `.go` `<= 350` lines (functions `< 40` lines); 100% English identifiers/filenames/test names (Vietnamese only in user-facing messages & VN tenant packs); zero comment slop (only `//go:`); zero band-aid/versioned filenames (`*_fix*`, `*_phase*`, `*_v2*`); 1:1 `<file>.go` → `<file>_test.go` (no `*_regression*_test.go` spam); zero 1-line pass-through wrappers or dead code.
- **Exact Placement (`cmd/` = DI only):** `cmd/eais/main.go` (`<= 20` lines) · `internal/httpapi/routes.go` (single route table — all `mux.HandleFunc` live here) · `handlers_<domain>.go` (thin adapter; never import `internal/store/pg/*`) · `bootstrap.go` (`s.recordAudit`, never `_, _ = s.auditChain.Append`) · `httpx/` (strict JSON decode) · `middleware/` (cross-cutting).
- **Correctness & Parity:** Exact `map[K]struct{}` / typed enums over substring checks; deterministic ASCII byte loops over `regexp` for slugs/IDs; Strategy/Registry over giant `switch`; `*big.Rat` for exact math/S9; keyset pagination & `singleflight` on hot paths; ONE production code path (zero dev/prod branching, zero hardcoded credentials/models — ENV-driven via `ServiceFromEnv`); NEVER put `TenantID` on client request structs (read from `contracts.Principal` / `contracts.TenantFrom(ctx)`).
- **Runtime Proof & Core Codeowners:** Reproduce bugs before fixing (`Triage → Repro → Minimal Provable Fix`). Changes to `core/policy/`, `core/contracts/`, `core/auth/`, `pkg/httpsec/`, `pkg/keyvault/`, `pkg/safenet/`, `pkg/sqlguard/`, `pkg/guardrails/`, `internal/store/pg/`, `db/migrations/`, `.repo-gates.json`, or `internal/gates/` require explicit human review + runtime proof.

## 2. Mandatory Verification (Before Every Commit)
```bash
./scripts/ci/verify.sh --fast && go test -count=1 ./<modified-packages>/...
```
*(Run `./scripts/ci/verify.sh --full` before release/PR merge. All 6 gates in `internal/gates/` MUST stay green.)*

## 3. On-Demand Skills (Load Only When Triggered — Layer 1)
- Runtime proof, Stop-the-Line bugfix, or Feature Map lookup → `eais-verify`
- Pre-commit cleanup, AST quality gate, or `.repo-gates.json` → `repo-quality-gate`
- Auth, RBAC, workspaces, agents, or access ceiling → `eais-enterprise-rbac`
- Onboarding a new tenant/workspace/bot (harness + prompt + config + DB pack) → `eais-project-onboarding`
- Schema-driven dynamic SQL/ask QA synthesis (100–200 fresh cases) → `eais-dynamic-qa-harness`
- Autonomous RAGAS/red-team QA & compounding memory → `eais-llm-qa-agent`
- Offline 8-component Harness2 evolution (`Propose → Probe → Compose → Reflect`) → `eais-harness-evolver`
- LLM/Vision/Audio/Embed ENV config audit or model-swap calibration → `eais-model-config-audit`
- Latency, PG/SQL, GC/RAM, or multi-stage Search/RAG performance → `eais-systems-perf`
- Phase-by-phase codebase architecture audit or slop hunting → `project-audit-mentor`
- Designing/refactoring context layers, RAG/SQL/Tool discovery, or slimming rules/skills → `progressive-disclosure`
