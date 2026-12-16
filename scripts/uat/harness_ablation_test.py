#!/usr/bin/env python3
"""Live A/B Harness Ablation Test: RAW Model (No Harness) vs EAIS 3-Tier Harness.

Measures the exact real-world lift of the Harness on the SAME model and SAME images:
  - Mode A (RAW): Open-ended prompt, default max_tokens=1024, no reasoning budget, no FACTS_FROM_CODE, strict JSON parse
  - Mode B (HARNESS): FACTS_FROM_CODE + Closed 6-Probe prompt + ENV-calibrated max_tokens/reasoning_effort + RecoverModelJSON + CalibratedVisionScore

Outputs concrete Delta metrics (delta_parse_ok, delta_mae) so you can PROVE whether
a Harness change helps or hurts before promoting it.
"""
import argparse
import base64
import json
import os
import sys
import time
import urllib.error
import urllib.request

sys.path.insert(0, os.path.dirname(__file__))
import lib
import vision_model_bench


def call_raw_no_harness(base_url, api_key, model, data_uri):
    body = {
        "model": model,
        "temperature": 0.0,
        "max_tokens": 1024,
        "messages": [
            {"role": "user", "content": [
                {"type": "text", "text": "Rate this website UI from 0 to 100 and list issues as JSON {\"score\": <0-100>, \"issues\": [...]}."},
                {"type": "image_url", "image_url": {"url": data_uri}},
            ]},
        ],
    }
    req = urllib.request.Request(
        base_url.rstrip("/") + "/chat/completions",
        data=json.dumps(body).encode("utf-8"),
        method="POST",
        headers={"Authorization": "Bearer " + api_key, "Content-Type": "application/json"},
    )
    t0 = time.perf_counter()
    try:
        with urllib.request.urlopen(req, timeout=90) as resp:
            raw = json.loads(resp.read().decode("utf-8", "replace"))
            ms = (time.perf_counter() - t0) * 1000.0
            content = ((raw.get("choices") or [{}])[0].get("message") or {}).get("content") or ""
            try:
                parsed = json.loads(content.strip())
                sc = parsed.get("score")
                ok = isinstance(sc, (int, float))
                return {"ok": ok, "score": float(sc) if ok else None, "ms": round(ms, 1)}
            except Exception:
                return {"ok": False, "score": None, "ms": round(ms, 1)}
    except urllib.error.HTTPError:
        return {"ok": False, "score": None, "ms": round((time.perf_counter() - t0) * 1000.0, 1)}


def main():
    ap = argparse.ArgumentParser(description="EAIS Live A/B Harness Ablation Test (RAW vs 3-Tier Harness)")
    ap.add_argument("--manifest", required=True, help="JSON manifest [{id, image_path, teacher_score, viewport}]")
    ap.add_argument("--limit", type=int, default=2, help="Number of samples to compare")
    ap.add_argument("--max-tokens", type=int, default=0, help="Harness max_tokens (0 = ENV or 3072)")
    ap.add_argument("--reasoning-effort", default="", help="Harness reasoning_effort (empty = ENV)")
    ap.add_argument("--out", default="/tmp/eais_vision_bench/ablation_report.json")
    args = ap.parse_args()

    env = lib.load_env()
    base_url = env.get("EAIS_VISION_BASE_URL") or env.get("EAIS_ANSWER_BASE_URL") or ""
    api_key = env.get("EAIS_VISION_API_KEY") or env.get("EAIS_ANSWER_API_KEY") or ""
    model = env.get("EAIS_VISION_MODEL") or ""
    max_tokens = args.max_tokens or int(env.get("EAIS_VISION_MAX_TOKENS") or 0) or 3072
    effort = (args.reasoning_effort or env.get("EAIS_VISION_REASONING_EFFORT") or "").strip()

    samples = json.load(open(args.manifest, encoding="utf-8"))[: max(1, args.limit)]
    raw_ok, har_ok = 0, 0
    raw_errs, har_errs = [], []
    rows = []

    print(f"ABLATION_START model={model} samples={len(samples)} harness_max_tokens={max_tokens} effort={effort or '<omitted>'}")
    for s in samples:
        raw_bytes, facts = vision_model_bench.inspect_image_header(s["image_path"])
        data_uri = f"data:{facts['mime']};base64," + base64.b64encode(raw_bytes).decode("ascii")

        r_raw = call_raw_no_harness(base_url, api_key, model, data_uri)
        if r_raw["ok"]:
            raw_ok += 1
            if s.get("teacher_score") is not None:
                raw_errs.append(abs(r_raw["score"] - s["teacher_score"]))

        st, content, _, ms = vision_model_bench.call_vision_model(
            base_url, api_key, model, facts, data_uri, s.get("viewport", "desktop"), max_tokens, effort, 0.0
        )
        parsed, ok = vision_model_bench.recover_json(content) if st == 200 else (None, False)
        h_score = None
        if ok:
            har_ok += 1
            ps = vision_model_bench.score_probes(parsed.get("probes"))
            kept, _, _ = vision_model_bench.validate_findings(parsed.get("findings"))
            h_score, _ = vision_model_bench.calibrated_score(ps, kept)
            if h_score is not None and s.get("teacher_score") is not None:
                har_errs.append(abs(h_score - s["teacher_score"]))

        row = {
            "id": s["id"],
            "teacher_score": s.get("teacher_score"),
            "raw_mode": r_raw,
            "harness_mode": {"ok": ok, "score": h_score, "ms": round(ms, 1)},
        }
        rows.append(row)
        print(f"  [{s['id']}] RAW(ok={r_raw['ok']}, score={r_raw['score']})  vs  HARNESS(ok={ok}, score={h_score}, teacher={s.get('teacher_score')})")

    raw_mae = round(sum(raw_errs) / len(raw_errs), 2) if raw_errs else None
    har_mae = round(sum(har_errs) / len(har_errs), 2) if har_errs else None
    summary = {
        "model": model,
        "samples": len(samples),
        "raw_parse_ok": raw_ok,
        "harness_parse_ok": har_ok,
        "delta_parse_ok": har_ok - raw_ok,
        "raw_mae": raw_mae,
        "harness_mae": har_mae,
        "harness_wins": har_ok >= raw_ok and (raw_mae is None or (har_mae is not None and har_mae <= raw_mae)),
        "rows": rows,
    }
    os.makedirs(os.path.dirname(os.path.abspath(args.out)), exist_ok=True)
    with open(args.out, "w", encoding="utf-8") as fh:
        json.dump(summary, fh, ensure_ascii=False, indent=2)
    print("ABLATION_SUMMARY:", json.dumps({k: v for k, v in summary.items() if k != "rows"}, ensure_ascii=False))
    sys.exit(0 if summary["harness_wins"] else 1)


if __name__ == "__main__":
    main()
