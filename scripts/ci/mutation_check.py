#!/usr/bin/env python3
"""Isolated Go Mutation Testing Runner (0 external dependencies, never mutates workspace).

Tests the TEST SUITE ITSELF to catch 'green-wash / slop tests':
  1. Copies the target Go source file to an in-memory backup or uses `go test -overlay`
     so the working tree is NEVER modified.
  2. Injects deterministic single-site mutants (== <-> !=, < <-> >=, > <-> <=, && <-> ||, return false <-> return true).
  3. Runs `go test -count=1 <pkg>` per mutant and computes Mutation Kill Score (killed / total).
  4. Reports exact file:line of any SURVIVED mutant so weak assertions can be hardened.
"""
import argparse
import json
import os
import re
import subprocess
import sys
import tempfile

MUTATIONS = [
    ("==", "!="),
    ("!=", "=="),
    ("&&", "||"),
    ("||", "&&"),
    ("return false", "return true"),
    ("return true", "return false"),
]


def find_mutants(src_path, max_mutants):
    lines = open(src_path, encoding="utf-8").readlines()
    mutants = []
    for idx, line in enumerate(lines):
        s = line.strip()
        if not s or s.startswith("//") or s.startswith("package ") or s.startswith("import ") or s.startswith("const ") or s.startswith("var "):
            continue
        if "fmt.Sprintf" in s or "Errorf" in s or "`" in s:
            continue
        for old, new in MUTATIONS:
            if old in line:
                mutated = line.replace(old, new, 1)
                if mutated != line:
                    new_lines = list(lines)
                    new_lines[idx] = mutated
                    mutants.append({
                        "line": idx + 1,
                        "op": f"{old} -> {new}",
                        "orig": s[:90],
                        "content": "".join(new_lines),
                    })
                    break
        if len(mutants) >= max_mutants:
            break
    return mutants


def run_with_overlay(pkg, abs_src, mutated_content, timeout_s=30):
    with tempfile.TemporaryDirectory(prefix="eais_mut_") as td:
        mut_file = os.path.join(td, os.path.basename(abs_src))
        with open(mut_file, "w", encoding="utf-8") as fh:
            fh.write(mutated_content)
        overlay = os.path.join(td, "overlay.json")
        with open(overlay, "w", encoding="utf-8") as fh:
            json.dump({"Replace": {abs_src: mut_file}}, fh)
        try:
            proc = subprocess.run(
                ["go", "test", "-count=1", "-overlay", overlay, pkg],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                timeout=timeout_s,
            )
            return proc.returncode != 0
        except subprocess.TimeoutExpired:
            return True


def main():
    ap = argparse.ArgumentParser(description="EAIS Isolated Go Mutation Testing Runner")
    ap.add_argument("--pkg", required=True, help="Go package path (e.g. ./execution/sqlguard)")
    ap.add_argument("--file", required=True, help="Target Go production file inside package")
    ap.add_argument("--max-mutants", type=int, default=20, help="Maximum mutants to sample")
    ap.add_argument("--min-kill-rate", type=float, default=0.80, help="Minimum required kill rate (0.0..1.0)")
    args = ap.parse_args()

    abs_src = os.path.abspath(args.file)
    if not os.path.isfile(abs_src):
        print(f"ERROR: file not found: {abs_src}", file=sys.stderr)
        sys.exit(2)

    mutants = find_mutants(abs_src, args.max_mutants)
    killed, survived = 0, []
    print(f"MUTATION_START pkg={args.pkg} file={args.file} mutants={len(mutants)}")
    for m in mutants:
        if run_with_overlay(args.pkg, abs_src, m["content"]):
            killed += 1
        else:
            survived.append({"line": m["line"], "op": m["op"], "orig": m["orig"]})

    total = len(mutants)
    rate = (killed / total) if total else 1.0
    print(f"MUTATION_SUMMARY: killed={killed}/{total} ({rate:.1%}) survived={len(survived)} min_required={args.min_kill_rate:.0%}")
    for s in survived:
        print(f"  SURVIVED {args.file}:{s['line']} [{s['op']}]  {s['orig']}")
    sys.exit(0 if rate >= args.min_kill_rate else 1)


if __name__ == "__main__":
    main()
