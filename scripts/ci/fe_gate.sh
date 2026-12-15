#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
UI_SRC="$ROOT/ui/web/src"

echo "==> [Structural Gate] Checking zero 'any' casts, unchecked auditChain swallows, and single route table"

if grep -rnE "(\bas any\b|:\s*any\b)" "$UI_SRC" --include="*.ts" --include="*.tsx" >/dev/null 2>&1; then
  echo "FAIL: Forbidden 'any' type found in ui/web/src:"
  grep -rnE "(\bas any\b|:\s*any\b)" "$UI_SRC" --include="*.ts" --include="*.tsx"
  exit 1
fi

if grep -rn "_, _ = .*auditChain\.Append" "$ROOT/internal" --include="*.go" --exclude="*_test.go" >/dev/null 2>&1; then
  echo "FAIL: Unchecked auditChain.Append found in internal/ — use s.recordAudit(...):"
  grep -rn "_, _ = .*auditChain\.Append" "$ROOT/internal" --include="*.go" --exclude="*_test.go"
  exit 1
fi

if grep -rn "mux\.HandleFunc(" "$ROOT/internal/httpapi" --include="*.go" --exclude="*_test.go" --exclude="routes.go" >/dev/null 2>&1; then
  echo "FAIL: mux.HandleFunc registered outside internal/httpapi/routes.go — keep ALL routes in routes.go:"
  grep -rn "mux\.HandleFunc(" "$ROOT/internal/httpapi" --include="*.go" --exclude="*_test.go" --exclude="routes.go"
  exit 1
fi

echo "PASS: Structural gate passed (0 violations)."
