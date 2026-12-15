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
  --fast  gofmt check, go vet (root + scripts), gatecheck AST, verify_diff Core Codeowners, root gate tests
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

echo "==> [1/4] gofmt check"
UNFORMATTED="$(gofmt -l core data intelligence reliability execution platform observability cmd internal evals .agents/skills/eais-verify/scripts .agents/skills/repo-quality-gate/scripts 2>/dev/null || true)"
if [[ -n "$UNFORMATTED" ]]; then
  echo "FAIL: unformatted Go files (run 'gofmt -w' on these):" >&2
  echo "$UNFORMATTED" >&2
  exit 1
fi

echo "==> [2/4] deterministic AST gatecheck"
go run ./.agents/skills/repo-quality-gate/scripts/gatecheck -config .repo-gates.json

echo "==> [3/4] diff & Core Codeowners check"
go run ./.agents/skills/eais-verify/scripts/verify_diff.go check

echo "==> [4/4] architecture & identity gates (internal/gates)"
go test -count=1 ./internal/gates/...
./scripts/ci/fe_gate.sh

if [[ "$MODE" == "full" ]]; then
  echo "==> [full 1/3] go vet ./..."
  go vet ./...

  echo "==> [full 2/3] go test -race -json -count=1 ./... + skip gate"
  TMP_EVENTS="$(mktemp)"
  trap 'rm -f "$TMP_EVENTS"' EXIT
  go test -race -json -count=1 ./... > "$TMP_EVENTS"
  go run ./.agents/skills/repo-quality-gate/scripts/gatecheck -skip-json "$TMP_EVENTS"

  if [[ -d ui/web ]]; then
    echo "==> [full 3/3] ui/web typecheck & build"
    (cd ui/web && bun run typecheck && bun run build)
  fi
fi

echo "PASS: verify.sh (--$MODE) completed cleanly."
