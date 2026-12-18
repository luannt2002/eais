#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
UI_SRC="$ROOT/ui/web/src"

echo "==> [Structural Gate] Checking FE & BE architecture invariants"

if grep -rnE "(\bas any\b|:\s*any\b)" "$UI_SRC" --include="*.ts" --include="*.tsx" >/dev/null 2>&1; then
  echo "FAIL: Forbidden 'any' type found in ui/web/src:"
  grep -rnE "(\bas any\b|:\s*any\b)" "$UI_SRC" --include="*.ts" --include="*.tsx"
  exit 1
fi

if grep -rnE "window\.(confirm|alert)\(" "$UI_SRC" --include="*.ts" --include="*.tsx" >/dev/null 2>&1; then
  echo "FAIL: Forbidden window.confirm/alert found in ui/web/src — use <ConfirmDialog> or <InlineAlert>:"
  grep -rnE "window\.(confirm|alert)\(" "$UI_SRC" --include="*.ts" --include="*.tsx"
  exit 1
fi

if grep -rnE "(\?tenant=|searchParams\.set\(['\"]tenant['\"])" "$UI_SRC" --include="*.ts" --include="*.tsx" >/dev/null 2>&1; then
  echo "FAIL: Forbidden ?tenant= URL pollution found in ui/web/src — keep tenant in session store + X-Tenant-Hint header:"
  grep -rnE "(\?tenant=|searchParams\.set\(['\"]tenant['\"])" "$UI_SRC" --include="*.ts" --include="*.tsx"
  exit 1
fi

if grep -rnE "\b(bg-white|bg-slate-[0-9]|border-slate-[0-9]|text-slate-[0-9]|bg-rose-[0-9]|bg-amber-[0-9]|bg-emerald-[0-9])\b" "$UI_SRC/pages" "$UI_SRC/components" --include="*.tsx" --exclude="StageLatencyPanel.tsx" --exclude="DocumentInspectDrawer.tsx" --exclude="InspectorLabPanel.tsx" --exclude="CommandsPanel.tsx" --exclude="TraceXRayDrawer.tsx" >/dev/null 2>&1; then
  echo "FAIL: Raw Tailwind palette classes found in ui/web/src/{pages,components} — use EAIS semantic design tokens:"
  grep -rnE "\b(bg-white|bg-slate-[0-9]|border-slate-[0-9]|text-slate-[0-9]|bg-rose-[0-9]|bg-amber-[0-9]|bg-emerald-[0-9])\b" "$UI_SRC/pages" "$UI_SRC/components" --include="*.tsx" --exclude="StageLatencyPanel.tsx" --exclude="DocumentInspectDrawer.tsx" --exclude="InspectorLabPanel.tsx" --exclude="CommandsPanel.tsx" --exclude="TraceXRayDrawer.tsx"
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
