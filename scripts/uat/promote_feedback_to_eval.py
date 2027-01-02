#!/usr/bin/env python3
"""1-Command Offline Loop: Promote QA Feedback (trace_id) to Golden Eval Regression Case."""
import argparse
import json
import os
import sys
from pathlib import Path


def load_cases(path: Path) -> tuple[dict | list, list[dict]]:
    if not path.exists():
        cases: list[dict] = []
        return {"cases": cases}, cases
    raw = json.loads(path.read_text(encoding="utf-8"))
    if isinstance(raw, dict):
        cases = raw.setdefault("cases", [])
        return raw, cases
    if isinstance(raw, list):
        return raw, raw
    raise ValueError(f"Unsupported golden dataset structure in {path}")


def promote_case(dataset_path: Path, trace_id: str, question: str, must_include: list[str], must_not_include: list[str], category: str) -> tuple[bool, dict]:
    container, cases = load_cases(dataset_path)
    case_id = f"REG-{trace_id[:8]}"
    for existing in cases:
        if existing.get("trace_id") == trace_id or existing.get("id") == case_id:
            return False, existing
    entry = {
        "id": case_id,
        "trace_id": trace_id,
        "category": category or "regression",
        "question": question.strip(),
        "must_include": [x.strip() for x in must_include if x.strip()],
        "must_not_include": [x.strip() for x in must_not_include if x.strip()],
    }
    cases.append(entry)
    dataset_path.parent.mkdir(parents=True, exist_ok=True)
    dataset_path.write_text(json.dumps(container, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    return True, entry


def verify_onboarding_offline(pack_dir: Path) -> dict:
    cases_file = pack_dir / "test_cases.json"
    docs_dir = pack_dir / "docs"
    if not cases_file.exists():
        raise FileNotFoundError(f"Missing {cases_file}")
    _, cases = load_cases(cases_file)
    corpus = ""
    doc_count = 0
    if docs_dir.is_dir():
        for f in sorted(docs_dir.rglob("*")):
            if f.is_file() and f.suffix.lower() in (".md", ".txt", ".csv"):
                corpus += "\n" + f.read_text(encoding="utf-8", errors="ignore")
                doc_count += 1
    corpus_low = corpus.lower()
    grounded = 0
    missing_terms: list[dict] = []
    for c in cases:
        cid = c.get("id", "CASE")
        reqs = c.get("must_include") or c.get("expected_keywords") or []
        miss = []
        for req in reqs:
            alts = [a.strip().lower() for a in str(req).split("|") if a.strip()]
            if alts and not any(a in corpus_low for a in alts):
                miss.append(req)
        if not miss:
            grounded += 1
        else:
            missing_terms.append({"id": cid, "missing_in_docs": miss})
    return {
        "pack_dir": str(pack_dir),
        "docs_scanned": doc_count,
        "cases_total": len(cases),
        "cases_grounded_in_docs": grounded,
        "grounding_rate": round(grounded / len(cases), 4) if cases else 1.0,
        "ungrounded": missing_terms[:10],
    }


def main() -> int:
    ap = argparse.ArgumentParser(description="Promote QA Feedback trace_id to Golden Eval or verify onboarding pack offline.")
    ap.add_argument("--dataset", default="", help="Target golden test_cases.json path")
    ap.add_argument("--trace-id", default="", help="Source trace_id from QA Feedback")
    ap.add_argument("--question", default="", help="User question that failed in production")
    ap.add_argument("--must-include", action="append", default=[], help="Required token/number in answer (repeatable)")
    ap.add_argument("--must-not-include", action="append", default=[], help="Forbidden token/number in answer (repeatable)")
    ap.add_argument("--category", default="regression", help="Eval case category")
    ap.add_argument("--verify-offline", default="", help="Onboarding directory to verify docs grounding offline")
    args = ap.parse_args()

    if args.verify_offline:
        rep = verify_onboarding_offline(Path(args.verify_offline))
        print(json.dumps(rep, ensure_ascii=False, indent=2))
        return 0 if rep["cases_total"] > 0 else 1

    if not args.dataset or not args.trace_id or not args.question:
        ap.error("--dataset, --trace-id, and --question are required unless --verify-offline is used")
    added, entry = promote_case(
        Path(args.dataset), args.trace_id, args.question,
        args.must_include, args.must_not_include, args.category,
    )
    print(json.dumps({"added": added, "case": entry}, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
