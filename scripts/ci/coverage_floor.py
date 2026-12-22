#!/usr/bin/env python3
"""Deterministic tiered Go coverage floor gate for EAIS.

Enforces non-regression floors by architectural tier without encouraging
superficial 100% tests on wiring/DTO/live-PG-only packages.
"""

from __future__ import annotations

import argparse
import re
import subprocess
import sys

MODULE = "github.com/luannt2002/eais/"

TIER1_CORE_SECURITY: dict[str, float] = {
    "core/decimal": 95.0,
    "core/policy": 90.0,
    "core/contracts": 95.0,
    "core/auth": 85.0,
    "pkg/guardrails": 90.0,
    "pkg/guardrails/rolemask": 95.0,
    "pkg/httpsec": 95.0,
    "pkg/keyvault": 85.0,
    "pkg/metrics": 95.0,
    "pkg/safenet": 88.0,
    "pkg/sqlguard": 85.0,
    "pkg/jsonrepair": 85.0,
    "internal/httpapi/httpx": 95.0,
}

TIER2_DOMAIN_EXECUTION: dict[str, float] = {
    "data/entityresolution": 90.0,
    "data/ingestion": 84.0,
    "data/normalization": 95.0,
    "data/sourceoftruth": 90.0,
    "execution/approvals": 88.0,
    "execution/brief": 84.0,
    "execution/dataguard": 90.0,
    "execution/dataguard/mongodb": 92.0,
    "execution/dataguard/mysql": 95.0,
    "execution/dataguard/postgres": 95.0,
    "execution/mcp": 90.0,
    "execution/nl2sql": 85.0,
    "execution/pipeline": 85.0,
    "execution/pipeline/evidence": 95.0,
    "execution/pipeline/ingress": 84.0,
    "execution/pipeline/rewrite": 95.0,
    "execution/toolcalling": 90.0,
    "execution/toolcalling/catalog": 95.0,
    "execution/workflow": 88.0,
    "intelligence/intent": 85.0,
    "intelligence/models": 82.0,
    "intelligence/rag": 90.0,
    "intelligence/rag/audit": 85.0,
    "intelligence/rag/chunk": 84.0,
    "intelligence/rag/parse": 90.0,
    "intelligence/rag/retrieve": 83.0,
    "intelligence/router": 90.0,
    "observability/telemetry": 92.0,
    "plugins/discrepancy": 92.0,
    "plugins/reconcile": 85.0,
    "reliability/grader": 85.0,
    "reliability/validation": 90.0,
}

COV_RE = re.compile(r"^ok\s+(\S+)\s+\S+\s+coverage:\s+([0-9.]+)%")


def main() -> int:
    parser = argparse.ArgumentParser(description="Verify tiered Go coverage floors.")
    parser.add_argument(
        "--tier",
        choices=["all", "tier1", "tier2"],
        default="all",
        help="Which tier set to check (default: all).",
    )
    args = parser.parse_args()

    floors: dict[str, float] = {}
    if args.tier in ("all", "tier1"):
        floors.update(TIER1_CORE_SECURITY)
    if args.tier in ("all", "tier2"):
        floors.update(TIER2_DOMAIN_EXECUTION)

    pkgs = ["./" + p for p in sorted(floors)]
    proc = subprocess.run(
        ["go", "test", "-count=1", "-cover", *pkgs],
        capture_output=True,
        text=True,
        check=False,
    )
    if proc.returncode != 0:
        sys.stderr.write(proc.stdout)
        sys.stderr.write(proc.stderr)
        return proc.returncode

    measured: dict[str, float] = {}
    for line in proc.stdout.splitlines():
        m = COV_RE.match(line.strip())
        if not m:
            continue
        pkg = m.group(1)
        if pkg.startswith(MODULE):
            pkg = pkg[len(MODULE) :]
        measured[pkg] = float(m.group(2))

    failures: list[str] = []
    for pkg, floor in sorted(floors.items()):
        got = measured.get(pkg)
        if got is None:
            failures.append(f"MISSING {pkg}: no coverage output (floor >= {floor:.1f}%)")
        elif got < floor:
            failures.append(f"BELOW   {pkg}: {got:.1f}% < floor {floor:.1f}%")

    if failures:
        print("COVERAGE_FLOOR: FAILED")
        for f in failures:
            print("  " + f)
        return 1

    print(f"COVERAGE_FLOOR: PASS ({len(floors)} packages verified against tiered floors)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
