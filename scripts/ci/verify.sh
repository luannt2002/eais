#!/usr/bin/env bash
set -euo pipefail

MODE="fast"
if [[ $# -gt 0 ]]; then
  case "$1" in
    --fast) MODE="fast" ;;
    --full) MODE="full" ;;
    -h|--help)
      cat <<'EOF'
Usage: ./scripts/ci/verify.sh [--fast | --full]

Modes:
  --fast  gofmt check, gatecheck AST, verify_diff Core Codeowners, internal/gates, fe_gate, agents/docs hygiene, model-config ENV contract
  --full  --fast + full go vet ./..., go test -race -count=1 ./... with skip-gate, and ui/web typecheck + build
EOF
      exit 0
      ;;
    *)
      echo "Unknown flag: $1 (use --fast, --full, or --help)" >&2
      exit 2
      ;;
  esac
fi

echo "==> [1/5] gofmt check"
UNFORMATTED="$(gofmt -l pkg core data intelligence reliability execution plugins modules observability cmd internal evals .agents/skills/eais-verify/scripts .agents/skills/repo-quality-gate/scripts 2>/dev/null || true)"
if [[ -n "$UNFORMATTED" ]]; then
  echo "FAIL: unformatted Go files (run 'gofmt -w' on these):" >&2
  echo "$UNFORMATTED" >&2
  exit 1
fi

echo "==> [2/5] deterministic AST gatecheck"
go run ./.agents/skills/repo-quality-gate/scripts/gatecheck -config .repo-gates.json

echo "==> [3/5] diff & Core Codeowners check"
go run ./.agents/skills/eais-verify/scripts/verify_diff.go check

echo "==> [4/5] architecture & identity gates (internal/gates + fe_gate)"
go test -count=1 ./internal/gates/...
./scripts/ci/fe_gate.sh

echo "==> [5/5] agents/docs hygiene, harness manifest, sealed oracle spec & model-config ENV gates"
python3 ./scripts/ci/agents_gate.py
python3 ./scripts/uat/harness_library.py audit
python3 -m unittest scripts/uat/test_harness_library.py
python3 ./scripts/uat/project_pack_lint.py --pack scripts/uat/project_pack.example.json
go test -count=1 -run "TestSealedOracleInvariantsContract" ./evals
go test -count=1 -run "TestServiceFromEnv|TestServiceConfigFailClosed|TestVisionOmitsReasoning" ./intelligence/models

if [[ "$MODE" == "full" ]]; then
  echo "==> [full 1/4] go vet ./..."
  go vet ./...

  echo "==> [full 2/4] go test -race -json -count=1 ./... + skip gate"
  TMP_EVENTS="$(mktemp)"
  trap 'rm -f "$TMP_EVENTS"' EXIT
  go test -race -json -count=1 ./... > "$TMP_EVENTS"
  go run ./.agents/skills/repo-quality-gate/scripts/gatecheck -skip-json "$TMP_EVENTS" -allow-skip scripts/ci/allowed_skips.txt

  echo "==> [full 3/4] isolated mutation testing on security & S9 validation core"
  python3 ./scripts/ci/mutation_check.py --pkg ./pkg/sqlguard --file pkg/sqlguard/guard.go --max-mutants 15 --min-kill-rate 0.90
  python3 ./scripts/ci/mutation_check.py --pkg ./core/policy --file core/policy/policy.go --max-mutants 15 --min-kill-rate 0.90
  python3 ./scripts/ci/mutation_check.py --pkg ./pkg/guardrails --file pkg/guardrails/dlp.go --max-mutants 15 --min-kill-rate 0.90
  python3 ./scripts/ci/mutation_check.py --pkg ./reliability/validation --file reliability/validation/table_binding.go --max-mutants 15 --min-kill-rate 0.90
  python3 ./scripts/ci/mutation_check.py --pkg ./reliability/validation --file reliability/validation/knowledge.go --max-mutants 15 --min-kill-rate 0.90

  if [[ -d ui/web ]]; then
    echo "==> [full 4/4] ui/web typecheck & build"
    (cd ui/web && bun run typecheck && bun run build)
  fi
fi

echo "PASS: verify.sh (--$MODE) completed cleanly."
