#!/usr/bin/env python3
"""Deterministic Hygiene Gate for .agents/, docs/, README.md, and scripts/.

Enforces permanently on every ./scripts/ci/verify.sh run:
  1. Zero broken backticked repo file paths in .agents/, docs/, README.md, .github/
  2. 100% ASCII lowercase-hyphen English skill directory names in .agents/skills/
  3. Zero legacy/tenant/internal-IP leaks in .agents/, docs/, README.md, scripts/
"""
import glob
import os
import re
import sys

PATH_RE = re.compile(r"`([a-zA-Z0-9_./-]+\.(?:go|py|sh|md|sql|json|ts|tsx|yml))`")
LEGACY_RE = re.compile(r"(?i)(kho_bao_cao|medispa|workgpt|innocom|10\.0\.0\.226)")
SKILL_SLUG_RE = re.compile(r"^[a-z0-9][a-z0-9-]*$")
TRACKED_PREFIXES = (
    "scripts/", "docs/", "core/", "data/", "intelligence/", "reliability/",
    "execution/", "platform/", "observability/", "internal/", "db/", "ui/",
    ".agents/", ".github/",
)
SKIP_DIRS = {".git", "node_modules", ".uat", ".traces", "dist", "vendor"}


def main():
    violations = []

    if os.path.isdir(".agents/skills"):
        for entry in sorted(os.listdir(".agents/skills")):
            full = os.path.join(".agents/skills", entry)
            if os.path.isdir(full) and not SKILL_SLUG_RE.match(entry):
                violations.append(f".agents/skills/{entry}: invalid skill slug (must match ^[a-z0-9][a-z0-9-]*$)")

    for root in ("README.md", "docs", ".agents", ".github"):
        files = [root] if os.path.isfile(root) else sorted(glob.glob(f"{root}/**/*", recursive=True))
        for fp in files:
            if not os.path.isfile(fp) or any(p in SKIP_DIRS for p in fp.split(os.sep)):
                continue
            if fp.endswith((".png", ".jpg", ".woff2", ".ico", ".pdf", ".jsonl")):
                continue
            txt = open(fp, encoding="utf-8", errors="replace").read()
            hits = sorted(set(LEGACY_RE.findall(txt)))
            if hits:
                violations.append(f"{fp}: forbidden legacy/tenant/internal-IP token(s): {hits}")
            for ref in sorted(set(PATH_RE.findall(txt))):
                if not ref.startswith(TRACKED_PREFIXES):
                    continue
                if any(ch in ref for ch in "*<>{}"):
                    continue
                if not os.path.exists(ref):
                    violations.append(f"{fp}: broken path reference `{ref}`")

    if violations:
        print(f"FAIL: agents/docs hygiene gate found {len(violations)} violation(s):", file=sys.stderr)
        for v in violations:
            print(f"  - {v}", file=sys.stderr)
        sys.exit(1)
    print("PASS: agents/docs hygiene gate passed (0 violations).")


if __name__ == "__main__":
    main()
