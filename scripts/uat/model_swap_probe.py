#!/usr/bin/env python3
"""Empirical Model-Swap Calibration Probe for EAIS.

Probes any chat-completions model (ANSWER, VISION, REWRITE, etc.) to determine:
  1. Whether the model accepts `reasoning: {effort: "low"}` or rejects it (400/422)
  2. Whether the model starves `message.content` with `reasoning_tokens`
  3. Recommended `EAIS_<ROLE>_MAX_TOKENS` and `EAIS_<ROLE>_REASONING_EFFORT` ENV profile

Zero model-specific hardcoding — measures real runtime behavior and prints an exact .env block.
"""
import argparse
import json
import math
import os
import sys
import time
import urllib.error
import urllib.request

sys.path.insert(0, os.path.dirname(__file__))
import lib
import vision_model_bench


def probe_call(base_url, api_key, model, max_tokens, reasoning_effort=""):
    body = {
        "model": model,
        "temperature": 0.0,
        "max_tokens": max_tokens,
        "messages": [
            {"role": "system", "content": "Return ONLY a valid JSON object: {\"status\":\"ok\",\"items\":[{\"id\":\"A1\",\"value\":100}]}"},
            {"role": "user", "content": "Emit the JSON object now."},
        ],
    }
    if reasoning_effort:
        body["reasoning"] = {"effort": reasoning_effort}
    req = urllib.request.Request(
        base_url.rstrip("/") + "/chat/completions",
        data=json.dumps(body).encode("utf-8"),
        method="POST",
        headers={"Authorization": "Bearer " + api_key, "Content-Type": "application/json"},
    )
    t0 = time.perf_counter()
    try:
        with urllib.request.urlopen(req, timeout=60) as resp:
            raw = json.loads(resp.read().decode("utf-8", "replace"))
            ms = (time.perf_counter() - t0) * 1000.0
            content = ((raw.get("choices") or [{}])[0].get("message") or {}).get("content") or ""
            usage = raw.get("usage") or {}
            comp = int(usage.get("completion_tokens") or 0)
            reas = int((usage.get("completion_tokens_details") or {}).get("reasoning_tokens") or 0)
            _, ok_json = vision_model_bench.recover_json(content)
            return {"http": 200, "ok_json": ok_json, "completion_tokens": comp, "reasoning_tokens": reas, "content_len": len(content), "ms": round(ms, 1)}
    except urllib.error.HTTPError as e:
        ms = (time.perf_counter() - t0) * 1000.0
        return {"http": e.code, "ok_json": False, "completion_tokens": 0, "reasoning_tokens": 0, "content_len": 0, "ms": round(ms, 1), "err": e.read().decode("utf-8", "replace")[:160]}


def recommend_max_tokens(base_probe, low_probe, is_reasoning):
    observed = max(base_probe.get("completion_tokens", 0), low_probe.get("completion_tokens", 0))
    raw = max(2048, int(math.ceil((observed * 2.5) / 512.0) * 512))
    if is_reasoning:
        raw = max(3072, raw)
    return min(8192, raw)


def main():
    ap = argparse.ArgumentParser(description="EAIS Model-Swap Empirical Calibration Probe")
    ap.add_argument("--role", default="VISION", help="EAIS role prefix: ANSWER, VISION, REWRITE, AUDIO")
    ap.add_argument("--model", default="", help="Override EAIS_<ROLE>_MODEL")
    ap.add_argument("--base-url", default="", help="Override EAIS_<ROLE>_BASE_URL")
    args = ap.parse_args()

    role = args.role.strip().upper()
    env = lib.load_env()
    base_url = args.base_url or env.get(f"EAIS_{role}_BASE_URL") or env.get("EAIS_ANSWER_BASE_URL") or ""
    api_key = env.get(f"EAIS_{role}_API_KEY") or env.get("EAIS_ANSWER_API_KEY") or ""
    model = args.model or env.get(f"EAIS_{role}_MODEL") or ""
    if not (base_url and api_key and model):
        print(f"ERROR: missing EAIS_{role}_BASE_URL / API_KEY / MODEL", file=sys.stderr)
        sys.exit(2)

    print(f"PROBING role={role} model={model}")
    p_plain = probe_call(base_url, api_key, model, max_tokens=512, reasoning_effort="")
    print("  [1] plain (no reasoning field, max_tokens=512):", json.dumps(p_plain))
    p_low = probe_call(base_url, api_key, model, max_tokens=1024, reasoning_effort="low")
    print("  [2] reasoning.effort=low (max_tokens=1024):    ", json.dumps(p_low))

    accepts_reasoning = p_low["http"] == 200
    is_reasoning = (p_plain["reasoning_tokens"] > 0) or (p_low["reasoning_tokens"] > 0)
    starved_plain = p_plain["http"] == 200 and not p_plain["ok_json"] and p_plain["reasoning_tokens"] >= 400

    rec_effort = "low" if (accepts_reasoning and (is_reasoning or starved_plain)) else ""
    rec_tokens = recommend_max_tokens(p_plain, p_low, is_reasoning)

    print(f"\n# [MODEL-SPECIFIC TUNING — empirically probed on {model}]")
    print(f"EAIS_{role}_MODEL={model}")
    print(f"EAIS_{role}_MAX_TOKENS={rec_tokens}")
    print(f"EAIS_{role}_REASONING_EFFORT={rec_effort}")
    print(f"EAIS_{role}_TEMPERATURE=0.0")


if __name__ == "__main__":
    main()
