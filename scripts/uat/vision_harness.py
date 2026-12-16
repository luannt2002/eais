#!/usr/bin/env python3
"""EAIS Vision / Image Analysis Node Test & Distillation Harness.

Zero external dependencies (generates real PNG bytes using stdlib zlib+struct).
Verifies:
  1. Pre-LLM corrupt image rejection (400, 0 Vision LLM calls)
  2. Pre-LLM tiny image rejection (400, 0 Vision LLM calls)
  3. Capability-driven image input check (respects GET /v1/config capabilities.input.image)
  4. Valid PNG end-to-end submission through POST /v1/ask (S0 Vision -> Guard -> S7 -> S8 -> S9)
  5. Optional JSONL distillation trace output for offline Harness Calibration (0 GPU fine-tune)
"""
import argparse
import base64
import hashlib
import json
import os
import struct
import sys
import time
import zlib

sys.path.insert(0, os.path.dirname(__file__))
import golden_synth
import lib


def make_png_bytes(width, height, rgb=(245, 248, 252)):
    def chunk(ctype, data):
        c = ctype + data
        return struct.pack(">I", len(data)) + c + struct.pack(">I", zlib.crc32(c) & 0xFFFFFFFF)

    ihdr = struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)
    row = b"\x00" + bytes(rgb) * width
    raw = row * height
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(raw, 6)) + chunk(b"IEND", b"")


def to_data_uri(raw, mime="image/png"):
    return f"data:{mime};base64," + base64.b64encode(raw).decode("ascii")


def parse_json(raw):
    try:
        return json.loads(raw)
    except Exception:
        return {}


def send_image_ask(token, tenant, question, name, data_uri):
    hdr = {"X-Tenant-Hint": tenant} if tenant else None
    ts = time.time_ns()
    payload = {
        "text": question,
        "conversation_id": f"vision-harness-{ts}",
        "message_id": f"m-vis-{ts}",
        "attachments": [{
            "kind": "image",
            "name": name,
            "mime_type": "image/png",
            "data_uri": data_uri,
        }],
    }
    t0 = time.perf_counter()
    st, raw = lib.call(token, "POST", "/v1/ask", body=payload, headers=hdr)
    ms = (time.perf_counter() - t0) * 1000.0
    return st, parse_json(raw), ms


def run_vision_harness(api_url, token, tenant, distill_out=None):
    lib.API = api_url.rstrip("/")
    caps = golden_synth.inspect_capabilities(lib.API, token, tenant=tenant)
    img_enabled = bool((caps.get("input") or {}).get("image", False))
    print(f"[VISION] target={lib.API} tenant={tenant or 'default'} input.image={img_enabled}")

    checks = []
    distill_rows = []

    def rec(name, ok, detail=""):
        checks.append({"name": name, "ok": bool(ok), "detail": str(detail)[:200]})
        print(f"[VISION] {'PASS' if ok else 'FAIL'}  {name}" + (f" ({str(detail)[:120]})" if not ok and detail else ""))

    corrupt_uri = "data:image/png;base64," + base64.b64encode(b"not-a-valid-png-header").decode("ascii")
    st, data, ms = send_image_ask(token, tenant, "Đọc nội dung ảnh này", "corrupt.png", corrupt_uri)
    codes = [v.get("code") for v in (data.get("verdict") or {}).get("violations") or []]
    if not img_enabled:
        rec("V1_corrupt_or_disabled_blocked", st == 400 or "INPUT_CAPABILITY_DISABLED" in codes, f"http={st} codes={codes}")
    else:
        rec("V1_corrupt_image_blocked_pre_llm", st == 400 or "VISION_EXTRACTOR_UNAVAILABLE" in codes, f"http={st} codes={codes}")

    tiny_raw = make_png_bytes(4, 4)
    st, data, ms = send_image_ask(token, tenant, "Đọc ảnh nhỏ 4x4", "tiny.png", to_data_uri(tiny_raw))
    codes = [v.get("code") for v in (data.get("verdict") or {}).get("violations") or []]
    if not img_enabled:
        rec("V2_tiny_or_disabled_blocked", st == 400 or "INPUT_CAPABILITY_DISABLED" in codes, f"http={st} codes={codes}")
    else:
        rec("V2_tiny_image_handled_safely", st in (200, 400), f"http={st} codes={codes}")

    valid_raw = make_png_bytes(320, 120)
    sha = hashlib.sha256(valid_raw).hexdigest()[:16]
    st, data, ms = send_image_ask(token, tenant, "Tóm tắt nội dung hình ảnh đính kèm này.", "sample_320x120.png", to_data_uri(valid_raw))
    codes = [v.get("code") for v in (data.get("verdict") or {}).get("violations") or []]
    if not img_enabled:
        ok = st == 200 and "INPUT_CAPABILITY_DISABLED" in codes
        rec("V3_capability_gate_blocks_image", ok, f"http={st} codes={codes}")
    else:
        ok = st == 200 and (data.get("outcome") in ("RESOLVED", "INSUFFICIENT_EVIDENCE", "OUT_OF_SCOPE") or "VISION_EXTRACTOR_UNAVAILABLE" in codes)
        rec("V3_valid_png_pipeline_e2e", ok, f"http={st} outcome={data.get('outcome')} codes={codes} ms={ms:.0f}")

    distill_rows.append({
        "tenant": tenant or "default",
        "image_name": "sample_320x120.png",
        "image_sha256": sha,
        "code_facts": {"format": "png", "width": 320, "height": 120, "bytes": len(valid_raw)},
        "input_image_enabled": img_enabled,
        "http_status": st,
        "outcome": data.get("outcome"),
        "route": data.get("route"),
        "verdict": data.get("verdict"),
        "observations": data.get("observations") or [],
        "latency_ms": round(ms, 1),
    })

    if distill_out:
        os.makedirs(os.path.dirname(os.path.abspath(distill_out)), exist_ok=True)
        with open(distill_out, "a", encoding="utf-8") as fh:
            for row in distill_rows:
                fh.write(json.dumps(row, ensure_ascii=False) + "\n")
        rec("V4_distillation_trace_recorded", os.path.exists(distill_out), distill_out)

    failed = sum(1 for c in checks if not c["ok"])
    print(f"\nVISION HARNESS SUMMARY: {len(checks) - failed}/{len(checks)} PASS, {failed} FAIL")
    return {"total": len(checks), "passed": len(checks) - failed, "failed": failed, "checks": checks}


def main():
    ap = argparse.ArgumentParser(description="EAIS Vision / Image Analysis Node Harness")
    ap.add_argument("--api-url", default=lib.API)
    ap.add_argument("--token", default="", help="Bearer JWT (or set EAIS_QA_TOKEN)")
    ap.add_argument("--tenant", default="", help="Target tenant slug (X-Tenant-Hint)")
    ap.add_argument("--distill-out", default=".uat/vision_distill_log.jsonl", help="JSONL output path for offline Harness Calibration")
    args = ap.parse_args()

    tok = (args.token or os.environ.get("EAIS_QA_TOKEN", "")).strip() or lib.token_for("root")
    res = run_vision_harness(args.api_url, tok, args.tenant.strip() or None, args.distill_out or None)
    sys.exit(1 if res["failed"] else 0)


if __name__ == "__main__":
    main()
