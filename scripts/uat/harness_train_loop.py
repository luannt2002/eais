#!/usr/bin/env python3
"""Unified Offline 'Train Harness' Loop (0 GPU Fine-Tune, 0 LLM Replay).

Combines:
  1. Distill-and-Prune & Core-Set Selection (distill_harness.py)
  2. 3-Stage Pre-LLM / LLM-Raw / Post-LLM Asymmetric Cost Replay (harness_optimize_loop.py)
  3. Reflective Mistake-Driven Proposal Synthesis (GEPA / TextGrad mindset):
     emits actionable harness_patch_proposals.json for Pre-LLM rules, taxonomy aliases,
     and closed binary probes based on real teacher/human failure clusters.
"""
import argparse
import json
import os
import sys

sys.path.insert(0, os.path.dirname(__file__))
import distill_harness
import harness_optimize_loop


def propose_harness_patches(distill_summary, opt_report):
    proposals = []
    dims = distill_summary.get("canonical_dimensions") or {}
    total_issues = sum(dims.values()) or 1
    other_cnt = dims.get("other", 0)
    if other_cnt / total_issues > 0.10:
        proposals.append({
            "priority": "P1",
            "layer": "POST_LLM_TAXONOMY",
            "signal": f"unmapped 'other' category accounts for {other_cnt}/{total_issues} ({other_cnt/total_issues:.1%})",
            "action": "Expand canonicalDimensionAliases in intelligence/models/vision_preflight.go from top unmapped categories.",
        })

    ceiling = distill_summary.get("teacher_disagreement_ceiling_mae")
    if ceiling is not None:
        proposals.append({
            "priority": "INFO",
            "layer": "EVAL_CEILING",
            "signal": f"teacher_disagreement_ceiling_mae={ceiling}",
            "action": f"Set student acceptance target MAE <= {ceiling}; stop prompt tuning once within teacher noise floor.",
        })

    dups = (opt_report.get("stage1_pre_llm") or {}).get("duplicate_pairs") or []
    if dups:
        proposals.append({
            "priority": "P2",
            "layer": "PRE_LLM_DEDUP",
            "signal": f"{len(dups)} duplicate sha256/dhash pairs found in trace",
            "action": "Short-circuit duplicate dhash images in Pre-LLM cache before calling Vision LLM.",
        })

    flips = (opt_report.get("stage2_llm_raw") or {}).get("outcome_flip_ids") or []
    if flips:
        proposals.append({
            "priority": "P1",
            "layer": "LLM_CLOSED_PROBES",
            "signal": f"{len(flips)} repeated items flipped outcome across pass^k trials",
            "action": "Convert ambiguous open-ended prompts into closed A/B/C probes with concrete few-shot boundary examples.",
        })

    prunable = distill_summary.get("prunable", 0)
    keep_core = distill_summary.get("keep_core", 0)
    if prunable > 0:
        proposals.append({
            "priority": "P2",
            "layer": "STORAGE_PRUNING_GATE",
            "signal": f"keep_core={keep_core}, prunable={prunable}",
            "action": "Archive/prune only PRUNABLE raw blobs in batches of 100-200 AFTER verifying compact JSONL + harness smoke test.",
        })
    return proposals


def main():
    ap = argparse.ArgumentParser(description="EAIS Unified Offline Train-Harness Pipeline")
    ap.add_argument("--input", required=True, help="Directory of teacher JSON traces or JSONL log")
    ap.add_argument("--out-dir", default=".uat/harness_train", help="Output directory for distilled artifacts & proposals")
    ap.add_argument("--fn-weight", type=float, default=3.0, help="Asymmetric FN penalty weight")
    ap.add_argument("--fp-weight", type=float, default=1.0, help="Asymmetric FP penalty weight")
    args = ap.parse_args()

    os.makedirs(args.out_dir, exist_ok=True)
    records = distill_harness.load_records(args.input)
    distill_summary, compact = distill_harness.distill(records)

    compact_path = os.path.join(args.out_dir, "distill_compact.jsonl")
    with open(compact_path, "w", encoding="utf-8") as fh:
        for row in compact:
            fh.write(json.dumps(row, ensure_ascii=False) + "\n")

    opt_report = {
        "total_rows": len(records),
        "stage1_pre_llm": harness_optimize_loop.audit_pre_llm(records),
        "stage2_llm_raw": harness_optimize_loop.audit_llm_raw(records),
        "stage3_post_llm_replay": harness_optimize_loop.replay_post_llm_grid(records, args.fn_weight, args.fp_weight),
    }
    proposals = propose_harness_patches(distill_summary, opt_report)

    bundle = {
        "distill_summary": distill_summary,
        "optimize_report": opt_report,
        "harness_patch_proposals": proposals,
        "compact_jsonl": compact_path,
    }
    out_json = os.path.join(args.out_dir, "train_harness_report.json")
    with open(out_json, "w", encoding="utf-8") as fh:
        json.dump(bundle, fh, ensure_ascii=False, indent=2)

    print(json.dumps(bundle, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
