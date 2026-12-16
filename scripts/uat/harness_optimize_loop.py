#!/usr/bin/env python3
"""3-Stage Offline Harness Optimization Loop (0-cost Replay, 0 GPU Fine-Tune).

Stage 1 (Pre-LLM Audit):
  Detects duplicate sha256 / perceptual dhash images (excluding degenerate all-0/all-f hashes)
  and measures deterministic pre-LLM block/hit coverage.
Stage 2 (LLM Raw Stability Audit):
  On repeated pass^k runs of the same image/case, separates hard outcome/doc_type flips
  from minor confidence jitter.
Stage 3 (Post-LLM 0-Cost Replay Grid Search):
  Replays saved trace rows across a grid of Post-LLM thresholds to minimize asymmetric
  enterprise error cost (FN weighted higher than FP by default) without calling any LLM.
"""
import argparse
import collections
import json
import os
import sys


def load_jsonl(path):
    rows = []
    with open(path, encoding="utf-8") as fh:
        for line in fh:
            if line.strip():
                rows.append(json.loads(line))
    return rows


def audit_pre_llm(rows):
    by_sha = collections.defaultdict(list)
    by_dhash = collections.defaultdict(list)
    unique_ids = set()
    det_blocks = 0

    for idx, r in enumerate(rows):
        item_id = str(r.get("image_id") or r.get("image_name") or f"row-{idx+1}")
        if item_id in unique_ids:
            continue
        unique_ids.add(item_id)
        sha = str(r.get("image_sha256") or "").strip()
        if sha:
            by_sha[sha].append(item_id)
        dhash = str((r.get("code_facts") or {}).get("dhash") or r.get("dhash") or "").strip().lower()
        if dhash and dhash not in ("0000000000000000", "ffffffffffffffff"):
            by_dhash[dhash].append(item_id)
        if r.get("route") == "REJECT" or r.get("outcome") == "PERMISSION_DENIED":
            det_blocks += 1

    dups = []
    seen = set()
    for sha, ids in by_sha.items():
        if len(ids) > 1:
            k = "|".join(sorted(ids))
            seen.add(k)
            dups.append({"by": "sha256", "key": sha[:12], "ids": ids})
    for dh, ids in by_dhash.items():
        if len(ids) > 1:
            k = "|".join(sorted(ids))
            if k not in seen:
                dups.append({"by": "dhash", "key": dh, "ids": ids})

    return {
        "unique_items": len(unique_ids),
        "deterministic_pre_llm_blocks": det_blocks,
        "duplicate_pairs": dups,
    }


def audit_llm_raw(rows):
    per_item = collections.defaultdict(list)
    for r in rows:
        key = str(r.get("image_id") or r.get("image_sha256") or r.get("image_name") or "")
        if key:
            per_item[key].append(r)

    measurable = 0
    outcome_stable = 0
    outcome_flips = []
    confidence_jitter = []

    for key, grp in per_item.items():
        if len(grp) < 2:
            continue
        measurable += 1
        outcomes = {str(x.get("outcome") or "") for x in grp}
        confs = {
            str(((x.get("observations") or [{}])[0].get("fields") or {}).get("_confidence") or "")
            for x in grp
        }
        if len(outcomes) == 1:
            outcome_stable += 1
            if len(confs) > 1:
                confidence_jitter.append(key)
        else:
            outcome_flips.append(key)

    return {
        "measurable_repeated_items": measurable,
        "outcome_stable": outcome_stable,
        "outcome_flip_ids": outcome_flips,
        "confidence_jitter_ids": confidence_jitter,
    }


def replay_post_llm_grid(rows, fn_weight=3.0, fp_weight=1.0):
    labeled = [r for r in rows if r.get("human_expected") in ("pass", "fail") and isinstance(r.get("score"), (int, float))]
    if not labeled:
        return {"status": "UNMEASURED", "reason": "no rows with both human_expected (pass|fail) and numeric score"}

    best = None
    for cutoff in range(35, 86, 5):
        tp = tn = fp = fn = 0
        for r in labeled:
            pred = "pass" if float(r["score"]) >= cutoff else "fail"
            truth = r["human_expected"]
            if truth == "fail" and pred == "fail":
                tp += 1
            elif truth == "pass" and pred == "pass":
                tn += 1
            elif truth == "pass" and pred == "fail":
                fp += 1
            else:
                fn += 1
        loss = fn * fn_weight + fp * fp_weight
        cand = {"cutoff": cutoff, "tp": tp, "tn": tn, "fp": fp, "fn": fn, "asymmetric_loss": round(loss, 2)}
        if best is None or cand["asymmetric_loss"] < best["asymmetric_loss"]:
            best = cand
    return {"status": "CALIBRATED", "labeled_n": len(labeled), "best": best}


def main():
    ap = argparse.ArgumentParser(description="EAIS 3-Stage Offline Harness Optimization Loop")
    ap.add_argument("--input", required=True, help="Path to JSONL trace log (e.g. .uat/vision_distill_log.jsonl)")
    ap.add_argument("--fn-weight", type=float, default=3.0, help="Asymmetric penalty weight for False Negatives")
    ap.add_argument("--fp-weight", type=float, default=1.0, help="Asymmetric penalty weight for False Positives")
    ap.add_argument("--out", help="Optional JSON output path")
    args = ap.parse_args()

    rows = load_jsonl(args.input)
    report = {
        "total_rows": len(rows),
        "stage1_pre_llm": audit_pre_llm(rows),
        "stage2_llm_raw": audit_llm_raw(rows),
        "stage3_post_llm_replay": replay_post_llm_grid(rows, args.fn_weight, args.fp_weight),
    }
    if args.out:
        os.makedirs(os.path.dirname(os.path.abspath(args.out)), exist_ok=True)
        with open(args.out, "w", encoding="utf-8") as fh:
            json.dump(report, fh, ensure_ascii=False, indent=2)
    print(json.dumps(report, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
