# EAIS Internal Testkit (`internal/testkit`)

**100% test-only fixture & deterministic regression harness.**  
Zero bytes from this package are ever imported by production `cmd/eais` or `ui/web` — production runs 100% DB-First from PostgreSQL RLS.

## Layout
- `testkit.go`: Reusable path and runtime loader helpers (`PackDir`, `SeedEntitiesPath`, `SeedFactsPath`, `WorldPath`, `LoadRuntime`).
- `pack_contract_test.go`, `pipeline_s4_routing_test.go`, `pipeline_regression_suite_test.go`, `pipeline_rag_and_audit_test.go`, `pipeline_verdict_gate_test.go`, `trace_scope_suite_test.go`: Canonical S0–S10, RBAC, `*big.Rat`, RAG, and trace-scope regression suites.
- `pack/`, `seed/`, `knowledge/`, `evals/`: Golden synthetic test fixtures (100% English filenames).
- `win/gen/`, `win/winrun/`: Deterministic synthetic world generator (`seed=42`) for HTTP API, C0–C7 commands, and G7 redteam tests.
