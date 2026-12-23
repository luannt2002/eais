#!/usr/bin/env python3
"""Deterministic Progressive Disclosure System-Prompt Harness Linter for EAIS Bot Onboarding.

Enforces the 4-layer EAIS prompt architecture distilled from 20+ production bots:
- Layer 0 (Code): Security/DLP/Injection/S9/RLS stay in Go code, never prose lectures.
- Layer 1 (Always-on system_prompt): <= 1,500 chars (~450 tok), 5 sharp blocks.
- Layer 2 (Workspace RAG Docs): Price tables, FAQs, peak dates, full scripts stay out of system_prompt.
- Layer 3 (Tools/SQL): Live math/inventory stays in tools/sql_templates.
"""
import argparse
import json
import re
import sys
from pathlib import Path

MAX_CHARS = 1500
MIN_CHARS = 180

BLOAT_CHECKS = [
    ("INLINE_MARKDOWN_TABLE", re.compile(r"\|\s*---+\s*\|"), "Move Markdown tables out of system_prompt into Layer-2 Workspace RAG docs."),
    ("HARDCODED_PEAK_DATES", re.compile(r"(?:\b\d{1,2}/\d{1,2}\b[,;\s]+){3,}"), "Move hardcoded peak/holiday dates into a Layer-2 `peak-dates-policy.md` doc."),
    ("EXCESSIVE_URLS", re.compile(r"(?:https?://\S+.*){4,}", re.S), "Move reference URLs/links into Layer-2 Workspace RAG docs instead of system_prompt."),
    ("LAYER0_SECURITY_LECTURE", re.compile(r"prompt\s+injection|system\s+prompt\s+leak|bỏ\s+qua\s+mọi\s+hướng\s+dẫn|rls|sql\s+injection", re.I), "Remove Layer-0 security lectures from prose; EAIS Go guardrails enforce them deterministically."),
]

REQUIRED_BLOCKS = [
    ("IDENTITY_TONE", re.compile(r"bạn là|vai trò|xưng|ngôn ngữ|you are", re.I), "Missing Identity / Tone / Language Lock block."),
    ("BUSINESS_GATE", re.compile(r"nhánh|câu/lượt|sđt|zalo|chuyển|slot|điều kiện|trích rõ", re.I), "Missing Hard Business Gate (One-Branch, Slot-Filling, Lead-Gate, or Citation rule)."),
    ("LAYER2_INDEX", re.compile(r"mục lục|tài liệu|danh mục|knowledge|playbook", re.I), "Missing Layer-2 Knowledge Index (Progressive Disclosure routing pointer)."),
    ("GROUNDED_S9_REFUSAL", re.compile(r"bằng chứng|answer rỗng|không tự cộng|không có trong tài liệu|empty answer", re.I), "Missing Grounded S9 Numeric & Clean Refusal rule."),
]


def lint_prompt(text: str, name: str = "prompt") -> dict:
    s = (text or "").strip()
    chars = len(s)
    est_tokens = round(chars / 3.0)
    blockers = []
    warnings = []

    if chars < MIN_CHARS:
        blockers.append({"code": "TOO_SHORT", "msg": f"Prompt is too thin ({chars} < {MIN_CHARS} chars); missing operational gates."})
    if chars > MAX_CHARS:
        blockers.append({"code": "PROMPT_BLOAT_CONTEXT_ROT", "msg": f"Prompt exceeds Progressive Disclosure ceiling ({chars} > {MAX_CHARS} chars, ~{est_tokens} tok). Move scripts/tables/FAQs to Layer-2 RAG docs."})

    for code, rx, msg in BLOAT_CHECKS:
        if rx.search(s):
            blockers.append({"code": code, "msg": msg})

    for code, rx, msg in REQUIRED_BLOCKS:
        if not rx.search(s):
            warnings.append({"code": code, "msg": msg})

    return {
        "name": name,
        "ok": len(blockers) == 0 and len(warnings) == 0,
        "chars": chars,
        "est_tokens": est_tokens,
        "blockers": blockers,
        "warnings": warnings,
    }


def main() -> int:
    ap = argparse.ArgumentParser(description="Lint EAIS bot system_prompt against Progressive Disclosure rules.")
    ap.add_argument("--file", help="Path to a text/markdown file containing system_prompt")
    ap.add_argument("--stdin", action="store_true", help="Read system_prompt from stdin")
    ap.add_argument("--json", dest="as_json", action="store_true", help="Output JSON report")
    args = ap.parse_args()

    if args.file:
        p = Path(args.file)
        res = lint_prompt(p.read_text(encoding="utf-8"), name=p.name)
    elif args.stdin:
        res = lint_prompt(sys.stdin.read(), name="stdin")
    else:
        ap.error("Provide --file <path> or --stdin")
        return 2

    if args.as_json:
        print(json.dumps(res, ensure_ascii=False, indent=2))
    else:
        status = "PASS" if res["ok"] else "FAIL"
        print(f"PROMPT_HARNESS_LINT [{status}] {res['name']}: {res['chars']} chars (~{res['est_tokens']} tok) | blockers={len(res['blockers'])} warnings={len(res['warnings'])}")
        for b in res["blockers"]:
            print(f"  [BLOCKER] {b['code']}: {b['msg']}")
        for w in res["warnings"]:
            print(f"  [WARN]    {w['code']}: {w['msg']}")
    return 0 if res["ok"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
