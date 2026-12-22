#!/usr/bin/env python3
"""Zero-dependency stress test for EAIS Pilot (/v1/ask text + media semaphore)."""
import argparse
import base64
import collections
import concurrent.futures
import json
import math
import sys
import time
import urllib.error
import urllib.request


def percentile(values, pct):
    if not values:
        return 0.0
    ordered = sorted(values)
    idx = min(len(ordered) - 1, max(0, math.ceil(len(ordered) * pct) - 1))
    return ordered[idx]


def make_payload(is_media, media_kb):
    if not is_media:
        return json.dumps({"text": "Báo cáo doanh thu theo chi nhánh tháng này"}).encode("utf-8")
    raw_b64 = base64.b64encode(b"A" * (media_kb * 1024)).decode("ascii")
    body = {
        "text": "Đọc ảnh hóa đơn này",
        "attachments": [
            {
                "kind": "image",
                "mime_type": "image/png",
                "data_uri": f"data:image/png;base64,{raw_b64}",
            }
        ],
    }
    return json.dumps(body).encode("utf-8")


def send_one(url, token, payload, timeout_s):
    req = urllib.request.Request(
        url,
        data=payload,
        method="POST",
        headers={
            "Authorization": f"Bearer {token}",
            "Content-Type": "application/json",
        },
    )
    t0 = time.perf_counter()
    try:
        with urllib.request.urlopen(req, timeout=timeout_s) as resp:
            resp.read()
            return resp.status, (time.perf_counter() - t0) * 1000.0, ""
    except urllib.error.HTTPError as e:
        e.read()
        return e.code, (time.perf_counter() - t0) * 1000.0, ""
    except Exception as e:
        return 0, (time.perf_counter() - t0) * 1000.0, str(e)


def main():
    p = argparse.ArgumentParser(description="EAIS Pilot concurrent stress test")
    p.add_argument("--base-url", required=True, help="e.g. https://api.example.com")
    p.add_argument("--token", required=True, help="Bearer JWT/token for /v1/ask")
    p.add_argument("--concurrency", type=int, default=50)
    p.add_argument("--requests", type=int, default=200)
    p.add_argument("--media-ratio", type=float, default=0.15, help="Fraction of media requests (0.0-1.0)")
    p.add_argument("--media-kb", type=int, default=128, help="Media attachment size in KB (>64KB triggers semaphore)")
    p.add_argument("--timeout", type=float, default=60.0)
    args = p.parse_args()

    url = args.base_url.rstrip("/") + "/v1/ask"
    text_payload = make_payload(False, 0)
    media_payload = make_payload(True, args.media_kb)
    media_every = int(round(1.0 / args.media_ratio)) if args.media_ratio > 0 else 0

    status_counts = collections.Counter()
    latencies_ms = []
    errors = []
    t_start = time.perf_counter()

    with concurrent.futures.ThreadPoolExecutor(max_workers=args.concurrency) as pool:
        futs = []
        for i in range(args.requests):
            use_media = media_every > 0 and (i % media_every == 0)
            futs.append(pool.submit(send_one, url, args.token, media_payload if use_media else text_payload, args.timeout))
        for fut in concurrent.futures.as_completed(futs):
            code, ms, err = fut.result()
            status_counts[str(code)] += 1
            latencies_ms.append(ms)
            if err:
                errors.append(err)

    elapsed = max(0.001, time.perf_counter() - t_start)
    err_5xx = sum(v for k, v in status_counts.items() if k == "0" or (k.isdigit() and int(k) >= 500 and int(k) != 503))
    summary = {
        "url": url,
        "concurrency": args.concurrency,
        "total_requests": args.requests,
        "elapsed_sec": round(elapsed, 2),
        "rps": round(args.requests / elapsed, 2),
        "p50_ms": round(percentile(latencies_ms, 0.50), 1),
        "p95_ms": round(percentile(latencies_ms, 0.95), 1),
        "p99_ms": round(percentile(latencies_ms, 0.99), 1),
        "status_counts": dict(status_counts),
        "media_503_count": status_counts.get("503", 0),
        "non_503_error_rate": round(err_5xx / max(1, args.requests), 4),
        "sample_errors": errors[:5],
    }
    print(json.dumps(summary, indent=2))
    return 1 if summary["non_503_error_rate"] > 0.02 else 0


if __name__ == "__main__":
    sys.exit(main())
