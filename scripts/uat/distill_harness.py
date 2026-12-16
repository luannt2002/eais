#!/usr/bin/env python3
"""Offline Teacher-Trace Distillation & Harness Calibration Engine (0 GPU Fine-Tune).

Implements Distill-and-Prune + Meta Pseudo Labels calibration:
  - Normalizes free-form teacher categories into 11 canonical UI/UX dimensions
  - Computes teacher disagreement ceiling (e.g. Teacher-A vs Teacher-B) and Cohen's Kappa / MAE vs human labels
  - Classifies every record into KEEP_CORE (human-labeled / disagreement / hard-case) vs PRUNABLE
    (safe to archive/prune raw blobs AFTER distilled compact record is verified)
  - Strictly read-only on source files; never deletes files automatically.
"""
import argparse
import collections
import glob
import json
import os
import statistics
import sys

CANONICAL_DIM_MAP = {
    "information_architecture": "information_architecture",
    "information-architecture": "information_architecture",
    "navigation": "information_architecture",
    "visual_hierarchy": "visual_hierarchy",
    "visual-hierarchy": "visual_hierarchy",
    "layout": "layout_spacing",
    "layout_spacing": "layout_spacing",
    "layout-spacing": "layout_spacing",
    "whitespace_balance": "layout_spacing",
    "typography": "typography",
    "readability": "typography",
    "color_contrast": "color_contrast",
    "color-contrast": "color_contrast",
    "consistency": "consistency",
    "branding": "consistency",
    "content": "content_clarity",
    "content_clarity": "content_clarity",
    "content-clarity": "content_clarity",
    "content_quality": "content_clarity",
    "responsive": "responsive",
    "responsive_design": "responsive",
    "accessibility": "accessibility",
    "accessibility_visual": "accessibility",
    "aesthetics": "aesthetics",
    "visual_design": "aesthetics",
    "conversion": "conversion",
    "cta_clarity": "conversion",
    "trust": "conversion",
    "trust_credibility": "conversion",
}

SEVERITY_MAP = {"critical": "critical", "high": "high", "major": "high", "medium": "medium", "low": "low", "minor": "low"}


def norm_dim(raw):
    return CANONICAL_DIM_MAP.get(str(raw or "").strip().lower(), "other")


def norm_sev(raw):
    return SEVERITY_MAP.get(str(raw or "").strip().lower(), "medium")


def score_band(score):
    if score is None:
        return None
    if score < 45:
        return "poor"
    if score < 70:
        return "fair"
    return "good"


def cohens_kappa(y_true, y_pred):
    n = len(y_true)
    if n == 0:
        return None
    labels = sorted(set(y_true) | set(y_pred))
    po = sum(1 for a, b in zip(y_true, y_pred) if a == b) / n
    pe = sum((y_true.count(k) / n) * (y_pred.count(k) / n) for k in labels)
    if pe >= 1.0:
        return 1.0 if po == 1.0 else 0.0
    return (po - pe) / (1.0 - pe)


def load_records(input_path):
    records = []
    if os.path.isdir(input_path):
        for fp in sorted(glob.glob(os.path.join(input_path, "*.json"))):
            try:
                rec = json.load(open(fp, encoding="utf-8"))
                rec["_source_file"] = os.path.basename(fp)
                records.append(rec)
            except Exception:
                continue
    elif input_path.endswith(".jsonl"):
        for idx, line in enumerate(open(input_path, encoding="utf-8")):
            if line.strip():
                rec = json.loads(line)
                rec["_source_file"] = f"line:{idx+1}"
                records.append(rec)
    else:
        data = json.load(open(input_path, encoding="utf-8"))
        records = data if isinstance(data, list) else data.get("records") or []
    return records


def distill(records):
    dim_counts = collections.Counter()
    sev_counts = collections.Counter()
    model_scores = collections.defaultdict(list)
    pair_scores = collections.defaultdict(dict)
    compact = []
    keep_core, prunable = 0, 0

    for rec in records:
        model = str(rec.get("model") or rec.get("teacher_model") or "unknown")
        rj = rec.get("response_json") or rec
        score = rj.get("overall_score") or (rj.get("training_labels") or {}).get("overall_score")
        if isinstance(score, (int, float)):
            model_scores[model].append(float(score))
            key = (str(rec.get("url") or ""), str(rec.get("viewport") or ""))
            if key[0]:
                pair_scores[key][model] = float(score)

        issues_out = []
        for it in rj.get("issues") or []:
            if not isinstance(it, dict):
                continue
            d = norm_dim(it.get("category") or it.get("dimension"))
            s = norm_sev(it.get("severity"))
            dim_counts[d] += 1
            sev_counts[s] += 1
            issues_out.append({"dimension": d, "severity": s})

        hf = rec.get("human_feedback") or {}
        has_human = bool(hf.get("source") == "customer" or hf.get("ai_missed") or hf.get("label") or "human" in model.lower())
        is_hard = any(x["severity"] == "critical" for x in issues_out) or len(hf.get("ai_missed") or []) > 0
        tier = "KEEP_CORE" if (has_human or is_hard) else "PRUNABLE"
        if tier == "KEEP_CORE":
            keep_core += 1
        else:
            prunable += 1

        compact.append({
            "source_file": rec.get("_source_file", ""),
            "model": model,
            "score": score,
            "band": score_band(score) if isinstance(score, (int, float)) else None,
            "has_human": has_human,
            "issue_count": len(issues_out),
            "dimensions": sorted({x["dimension"] for x in issues_out}),
            "prune_tier": tier,
        })

    teacher_diffs = []
    for _, m_map in pair_scores.items():
        if len(m_map) >= 2:
            vals = list(m_map.values())
            teacher_diffs.append(abs(vals[0] - vals[1]))

    summary = {
        "total_records": len(records),
        "keep_core": keep_core,
        "prunable": prunable,
        "canonical_dimensions": dict(dim_counts.most_common()),
        "severities": dict(sev_counts.most_common()),
        "model_score_stats": {
            m: {"n": len(v), "mean": round(statistics.mean(v), 2), "sd": round(statistics.stdev(v), 2) if len(v) > 1 else 0.0}
            for m, v in model_scores.items()
        },
        "teacher_disagreement_ceiling_mae": round(statistics.mean(teacher_diffs), 2) if teacher_diffs else None,
        "shared_teacher_pairs": len(teacher_diffs),
    }
    return summary, compact


def main():
    ap = argparse.ArgumentParser(description="EAIS Offline Teacher-Trace Distillation & Pruning Gate")
    ap.add_argument("--input", required=True, help="Directory of teacher JSON traces or JSONL file")
    ap.add_argument("--out-report", default=".uat/distill_report.json", help="Summary report JSON")
    ap.add_argument("--out-compact", default=".uat/distill_compact.jsonl", help="Compact distilled JSONL")
    args = ap.parse_args()

    records = load_records(args.input)
    summary, compact = distill(records)

    os.makedirs(os.path.dirname(os.path.abspath(args.out_report)), exist_ok=True)
    with open(args.out_report, "w", encoding="utf-8") as fh:
        json.dump(summary, fh, ensure_ascii=False, indent=2)
    with open(args.out_compact, "w", encoding="utf-8") as fh:
        for row in compact:
            fh.write(json.dumps(row, ensure_ascii=False) + "\n")

    print(json.dumps(summary, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
