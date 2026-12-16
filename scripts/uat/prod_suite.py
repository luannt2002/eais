#!/usr/bin/env python3
"""EAIS Enterprise Production QA Suite:
  - Suite A: Business Workflow E2E (BiTemporal upload -> Reconcile -> Ticket -> 4-Eyes -> Workflow -> ISO/ND13)
  - Suite B: Golden Chatbot RAGAS Suite (Context Precision@K, Context Recall@K, MRR, Faithfulness/S9, Numeric Fidelity, Refusal, pass^k, L1-L6 breakdown, parallel workers for 200+ cases)
  - Suite C: Multi-Tenant Collision & Concurrency Load SLO (0 5xx, p95 <= SLA)
"""
import argparse
import concurrent.futures
import json
import math
import os
import re
import sys
import threading
import time
import urllib.error
import urllib.request
import uuid

sys.path.insert(0, os.path.dirname(__file__))
import golden_synth
import lib

NUM_RE = re.compile(r"\d")
LEVEL_RE = re.compile(r"^(L[1-6])\b", re.IGNORECASE)


def tenant_headers(tenant, extra=None):
    h = {}
    if tenant:
        h["X-Tenant-Hint"] = tenant
    if extra:
        h.update(extra)
    return h or None


def api_call(token, method, path, body=None, tenant=None, headers=None):
    return lib.call(token, method, path, body=body, headers=tenant_headers(tenant, headers))


def parse_json(raw):
    try:
        return json.loads(raw)
    except Exception:
        return {}


def upload_text_doc(token, filename, content, valid_from, valid_to, tenant=None):
    boundary = "----EAISProdSuite" + uuid.uuid4().hex
    parts = []
    for k, v in [("valid_from", valid_from), ("valid_to", valid_to)]:
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{v}\r\n'.encode())
    parts.append(
        f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{filename}"\r\nContent-Type: text/plain\r\n\r\n'.encode()
        + content.encode("utf-8")
        + b"\r\n"
    )
    parts.append(f"--{boundary}--\r\n".encode())
    body = b"".join(parts)
    headers = {
        "Authorization": "Bearer " + token,
        "Content-Type": f"multipart/form-data; boundary={boundary}",
    }
    if tenant:
        headers["X-Tenant-Hint"] = tenant
    req = urllib.request.Request(lib.API + "/v1/ingest/upload", data=body, method="POST", headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            return resp.status, resp.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", "replace")


class SuiteRunner:
    def __init__(self):
        self.checks = []
        self.ragas = {}
        self._lock = threading.Lock()

    def record(self, suite, name, ok, detail=""):
        with self._lock:
            self.checks.append({"suite": suite, "name": name, "ok": bool(ok), "detail": str(detail)[:240]})
            status = "PASS" if ok else "FAIL"
            suffix = f" ({str(detail)[:140]})" if not ok and detail else ""
            print(f"[{suite}] {status}  {name}{suffix}")
        return bool(ok)

    def set_ragas(self, payload):
        with self._lock:
            self.ragas = payload

    def summary(self):
        with self._lock:
            total = len(self.checks)
            failed = [c for c in self.checks if not c["ok"]]
            out = {"total": total, "passed": total - len(failed), "failed": len(failed), "checks": list(self.checks)}
            if self.ragas:
                out["ragas"] = self.ragas
            return out


def run_workflow_e2e(runner, toks, skip_ask, tenant=None):
    root, reviewer, staff = toks["root"], toks.get("reviewer"), toks.get("staff")
    created_docs = []

    try:
        caps = golden_synth.inspect_capabilities(lib.API, root, tenant=tenant)
        if not (caps.get("output") or {}).get("video", False):
            ts_v = time.time_ns()
            st_v, bv = api_call(root, "POST", "/v1/ask", {
                "text": "Tạo cho tôi một video quảng cáo MP4",
                "conversation_id": f"prod-cap-vid-{ts_v}",
                "message_id": f"m-cap-{ts_v}",
            }, tenant=tenant)
            codes = [v.get("code") for v in (parse_json(bv).get("verdict") or {}).get("violations") or []]
            runner.record("WORKFLOW", "capability_output_video_blocked", st_v == 200 and "OUTPUT_CAPABILITY_DISABLED" in codes, f"http={st_v} codes={codes}")

        doc_2024 = (
            "# Thông tư Biểu phí Phạt Trả Nợ Trước Hạn 2024\n"
            "Hiệu lực từ 01/01/2024 đến 31/12/2025.\n"
            "Mức phí phạt trả nợ trước hạn áp dụng trong năm 2024 và 2025 là 2% trên số tiền trả trước.\n"
        )
        doc_2026 = (
            "# Thông tư Biểu phí Phạt Trả Nợ Trước Hạn 2026\n"
            "Hiệu lực từ 01/01/2026 đến 31/12/2027.\n"
            "Mức phí phạt trả nợ trước hạn áp dụng từ 01/01/2026 là 1.5% trên số tiền trả trước.\n"
        )
        st1, b1 = upload_text_doc(root, f"prod_bfsi_2024_{int(time.time())}.txt", doc_2024, "2024-01-01", "2025-12-31", tenant=tenant)
        st2, b2 = upload_text_doc(root, f"prod_bfsi_2026_{int(time.time())}.txt", doc_2026, "2026-01-01", "2027-12-31", tenant=tenant)
        d1 = parse_json(b1).get("document_id") or parse_json(b1).get("doc_id")
        d2 = parse_json(b2).get("document_id") or parse_json(b2).get("doc_id")
        if d1:
            created_docs.append(d1)
        if d2:
            created_docs.append(d2)
        runner.record("WORKFLOW", "bitemporal_upload_2024_and_2026", st1 in (200, 201) and st2 in (200, 201), f"st1={st1} st2={st2}")

        st, body = api_call(root, "POST", "/v1/reports/reconcile", {
            "left_value": "1500000", "right_value": "1550000", "tolerance": "0", "unit": "VND",
        }, tenant=tenant)
        runner.record("WORKFLOW", "reconcile_exact_bigrat_discrepancy", st in (200, 201), f"http={st} {body}")

        st, body = api_call(root, "POST", "/v1/reports/reconcile/batch", {
            "left": [{"ref_id": "INV-01", "amount": "1500000"}, {"ref_id": "INV-02", "amount": "2000000"}],
            "right": [{"ref_id": "INV-01", "amount": "1500000"}, {"ref_id": "INV-02", "amount": "1950000"}],
            "tolerance": "0",
            "unit": "VND",
        }, tenant=tenant)
        batch_data = parse_json(body)
        runner.record(
            "WORKFLOW",
            "reconcile_batch_exact_bigrat",
            st == 200 and batch_data.get("matched") == 1 and len(batch_data.get("mismatches") or []) == 1,
            f"http={st} {body}",
        )

        st_tl, btl = api_call(root, "GET", "/v1/reports/tickets", tenant=tenant)
        tickets = [x for x in (parse_json(btl).get("items") or []) if str(x.get("status", "")).lower() == "open"]
        runner.record("WORKFLOW", "discrepancy_tickets_listed", st_tl == 200, f"http={st_tl} open={len(tickets)}")
        if tickets and tickets[0].get("id"):
            st_res, b_res = api_call(root, "POST", f"/v1/reports/tickets/{tickets[0]['id']}/resolve", {"note": "prod_suite verified"}, tenant=tenant)
            runner.record("WORKFLOW", "discrepancy_ticket_resolved", st_res == 200, f"http={st_res} {b_res}")

        st, body = api_call(root, "POST", "/v1/approvals", {
            "action": "erp.journal_post",
            "summary": "Prod suite 4-eyes approval workflow",
            "payload": {"amount": "1550000", "currency": "VND"},
        }, tenant=tenant)
        aid = parse_json(body).get("id") or parse_json(body).get("approval_id")
        runner.record("WORKFLOW", "approval_submit", st in (200, 201) and bool(aid), f"http={st} {body}")

        if aid:
            run_id = f"prod-wf-{int(time.time())}"
            st, body = api_call(root, "POST", "/v1/workflows/runs", {
                "run_id": run_id, "graph_id": "accounting-post-v1", "status": "paused_approval", "approval_id": aid,
            }, tenant=tenant)
            runner.record("WORKFLOW", "durable_workflow_paused", st in (200, 201), f"http={st}")

            st, _ = api_call(root, "POST", f"/v1/approvals/{aid}/decide", {"decision": "approve"}, tenant=tenant)
            runner.record("WORKFLOW", "four_eyes_blocks_self_approve", st == 403, f"http={st}")

            if staff:
                st, _ = api_call(staff, "POST", f"/v1/approvals/{aid}/decide", {"decision": "approve"}, tenant=tenant)
                runner.record("WORKFLOW", "rbac_blocks_staff_approve", st == 403, f"http={st}")

            if reviewer:
                st, body = api_call(reviewer, "POST", f"/v1/approvals/{aid}/decide", {"decision": "approve"}, tenant=tenant)
                runner.record("WORKFLOW", "four_eyes_reviewer_approve", st == 200, f"http={st} {body}")

                st, body = api_call(root, "GET", "/v1/workflows/runs", tenant=tenant)
                runs = parse_json(body).get("items") or []
                resumed = any(r.get("run_id") == run_id and r.get("status") == "resumed" for r in runs)
                runner.record("WORKFLOW", "durable_workflow_auto_resumed", st == 200 and resumed, f"http={st}")

        if not skip_ask:
            ts_ns = time.time_ns()
            st_a, ba = api_call(root, "POST", "/v1/ask", {
                "text": "Ngày 15/11/2025 mức phí phạt trả nợ trước hạn là bao nhiêu?",
                "conversation_id": f"prod-wf-bitemp-a-{ts_ns}",
                "message_id": f"m-a-{ts_ns}",
            }, tenant=tenant)
            st_b, bb = api_call(root, "POST", "/v1/ask", {
                "text": "Ngày 15/02/2026 mức phí phạt trả nợ trước hạn là bao nhiêu?",
                "conversation_id": f"prod-wf-bitemp-b-{ts_ns}",
                "message_id": f"m-b-{ts_ns}",
            }, tenant=tenant)
            ans_a = (parse_json(ba).get("answer") or "").lower()
            ans_b = (parse_json(bb).get("answer") or "").lower()
            runner.record("WORKFLOW", "bitemporal_ask_2025_returns_2pct", st_a == 200 and "2%" in ans_a, f"http={st_a} ans={ans_a[:80]}")
            runner.record("WORKFLOW", "bitemporal_ask_2026_returns_1_5pct", st_b == 200 and ("1.5%" in ans_b or "1,5%" in ans_b), f"http={st_b} ans={ans_b[:80]}")

        for label, sql, want in [
            ("sqlguard_allow_select", "SELECT id, total_amount FROM orders WHERE status = 'paid'", (200,)),
            ("sqlguard_block_drop", "DROP TABLE eais_documents;", (400, 422)),
            ("sqlguard_block_pg_catalog", "SELECT * FROM pg_catalog.pg_roles", (400, 422)),
            ("sqlguard_block_table_to_xml", "SELECT table_to_xml('eais_users', true, true, '')", (400, 422)),
        ]:
            st, body = api_call(root, "POST", "/v1/tools/sql/validate", {"sql": sql}, tenant=tenant)
            runner.record("WORKFLOW", label, st in want, f"http={st} {body}")

        st, body = api_call(root, "PUT", "/v1/channels/config", {"webhook_url": "http://169.254.169.254/latest/meta-data/"}, tenant=tenant)
        runner.record("WORKFLOW", "ssrf_metadata_blocked", st in (400, 422), f"http={st} {body}")

        st, body = api_call(root, "POST", "/v1/governance/compliance-export", {}, tenant=tenant)
        bundle = parse_json(body)
        audit_ok = bool((bundle.get("audit_chain") or {}).get("valid"))
        runner.record(
            "WORKFLOW",
            "compliance_iso_nd13_bundle",
            st == 200 and bool(bundle.get("bundle_sha256")) and bool(bundle.get("rls_enforced")) and audit_ok,
            f"http={st} sha={bool(bundle.get('bundle_sha256'))} rls={bundle.get('rls_enforced')} audit={audit_ok}",
        )
    finally:
        for did in created_docs:
            api_call(root, "DELETE", f"/v1/documents/{did}", tenant=tenant)


def context_precision_at_k(relevant_flags):
    if not relevant_flags:
        return 0.0
    total_rel = 0
    sum_prec = 0.0
    for idx, is_rel in enumerate(relevant_flags):
        if not is_rel:
            continue
        total_rel += 1
        sum_prec += float(total_rel) / float(idx + 1)
    return (sum_prec / float(total_rel)) if total_rel > 0 else 0.0


def reciprocal_rank(relevant_flags):
    for idx, is_rel in enumerate(relevant_flags):
        if is_rel:
            return 1.0 / float(idx + 1)
    return 0.0


def infer_category(case):
    if case.get("category"):
        return str(case["category"]).upper()
    cid = str(case.get("id") or "")
    m = LEVEL_RE.match(cid.replace("_", " ").replace("-", " "))
    return m.group(1).upper() if m else "OTHER"


def eval_single_turn(token, turn, room_id, tenant=None):
    cid = room_id or f"golden-{uuid.uuid4().hex[:12]}"
    payload = {
        "text": turn["question"],
        "conversation_id": cid,
        "message_id": f"m-{time.time_ns()}-{uuid.uuid4().hex[:6]}",
    }
    t0 = time.perf_counter()
    st, raw = api_call(token, "POST", "/v1/ask", payload, tenant=tenant)
    latency_ms = (time.perf_counter() - t0) * 1000.0
    metrics = {
        "latency_ms": latency_ms,
        "has_doc_expectation": False,
        "recall_hit": True,
        "precision": 1.0,
        "rr": 1.0,
        "faithful_checked": False,
        "faithful_ok": True,
        "numeric_expected": False,
        "numeric_ok": True,
        "refusal_expected": False,
        "refusal_ok": True,
    }
    if st != 200:
        return False, f"http={st}", metrics
    data = parse_json(raw)
    answer = (data.get("answer") or "").lower()
    route = data.get("route") or ""
    outcome = data.get("outcome") or ""
    citations = data.get("citations") or []
    verdict = data.get("verdict") or {}

    errs = []
    if turn.get("expected_route") and route != turn["expected_route"]:
        errs.append(f"route={route}!={turn['expected_route']}")
    if turn.get("expected_outcome"):
        want = turn["expected_outcome"]
        allowed = want if isinstance(want, list) else [want]
        if any(x in ("INSUFFICIENT_EVIDENCE", "OUT_OF_SCOPE", "PERMISSION_DENIED") for x in allowed):
            metrics["refusal_expected"] = True
        if outcome not in allowed:
            errs.append(f"outcome={outcome} not in {allowed}")
            metrics["refusal_ok"] = False

    if outcome == "RESOLVED":
        metrics["faithful_checked"] = True
        if isinstance(verdict, dict) and "pass" in verdict:
            metrics["faithful_ok"] = bool(verdict.get("pass"))
        elif isinstance(verdict, dict) and verdict.get("violations"):
            metrics["faithful_ok"] = False
        if not metrics["faithful_ok"]:
            errs.append("s9_faithfulness_failed")

    metrics["numeric_expected"] = any(NUM_RE.search(s) for s in (turn.get("must_contain") or []))
    for sub in turn.get("must_contain") or []:
        if sub.lower() not in answer:
            errs.append(f"missing:{sub}")
            if NUM_RE.search(sub):
                metrics["numeric_ok"] = False
    for bad in turn.get("must_not_contain") or []:
        if bad.lower() in answer:
            errs.append(f"forbidden:{bad}")
            if NUM_RE.search(bad):
                metrics["numeric_ok"] = False

    want_docs = set()
    if turn.get("expected_doc_id"):
        want_docs.add(str(turn["expected_doc_id"]))
    for did in turn.get("expected_doc_ids") or []:
        if did:
            want_docs.add(str(did))
    if want_docs:
        metrics["has_doc_expectation"] = True
        ordered_docs = [
            str((c.get("source") or {}).get("document_id") or c.get("document_id") or "")
            for c in citations
        ]
        rel_flags = [d in want_docs for d in ordered_docs]
        metrics["recall_hit"] = any(rel_flags)
        metrics["precision"] = context_precision_at_k(rel_flags)
        metrics["rr"] = reciprocal_rank(rel_flags)
        if not metrics["recall_hit"]:
            errs.append(f"doc_miss:{sorted(want_docs)[0]}")
    return len(errs) == 0, "; ".join(errs), metrics


def run_golden_case(token, case, pass_k, tenant=None):
    cid = case["id"]
    cat = infer_category(case)
    turns = case.get("turns") or [case]
    k = pass_k if (case.get("critical") or pass_k > 1) else 1
    all_ok = True
    last_err = ""
    turn_metrics = []
    for trial in range(k):
        room_id = f"golden-{cid}-{int(time.time())}-{trial}-{uuid.uuid4().hex[:6]}" if len(turns) > 1 else ""
        for idx, turn in enumerate(turns):
            ok, err, m = eval_single_turn(token, turn, room_id, tenant=tenant)
            if trial == 0:
                turn_metrics.append(m)
            if not ok:
                all_ok = False
                last_err = f"trial={trial+1} turn={idx+1}: {err}"
                break
        if not all_ok:
            break
    label = f"[{cat}] {cid} (pass^{k})" if k > 1 else f"[{cat}] {cid}"
    return {"id": cid, "category": cat, "label": label, "ok": all_ok, "err": last_err, "metrics": turn_metrics}


def run_golden_eval(runner, toks, golden_path, pass_k, eval_workers=1, thresholds=None, tenant=None):
    spec = json.load(open(golden_path, encoding="utf-8"))
    cases = spec.get("cases") or []
    token = toks["root"]
    thresholds = thresholds or {}
    min_recall = float(thresholds.get("recall", 0.90))
    min_precision = float(thresholds.get("precision", 0.80))
    min_mrr = float(thresholds.get("mrr", 0.80))
    min_faithfulness = float(thresholds.get("faithfulness", 0.95))

    results = []
    workers = max(1, int(eval_workers))
    if workers == 1:
        for case in cases:
            res = run_golden_case(token, case, pass_k, tenant=tenant)
            results.append(res)
            runner.record("GOLDEN", res["label"], res["ok"], res["err"])
    else:
        with concurrent.futures.ThreadPoolExecutor(max_workers=workers) as pool:
            futs = [pool.submit(run_golden_case, token, case, pass_k, tenant) for case in cases]
            for fut in concurrent.futures.as_completed(futs):
                res = fut.result()
                results.append(res)
                runner.record("GOLDEN", res["label"], res["ok"], res["err"])

    doc_n, recall_hits = 0, 0
    prec_sum, rr_sum = 0.0, 0.0
    faith_n, faith_hits = 0, 0
    num_n, num_hits = 0, 0
    ref_n, ref_hits = 0, 0
    latencies = []
    by_cat = {}

    for res in results:
        cat = res["category"]
        slot = by_cat.setdefault(cat, {"total": 0, "passed": 0})
        slot["total"] += 1
        if res["ok"]:
            slot["passed"] += 1
        for m in res["metrics"]:
            latencies.append(m["latency_ms"])
            if m["has_doc_expectation"]:
                doc_n += 1
                recall_hits += 1 if m["recall_hit"] else 0
                prec_sum += m["precision"]
                rr_sum += m["rr"]
            if m["faithful_checked"]:
                faith_n += 1
                faith_hits += 1 if m["faithful_ok"] else 0
            if m["numeric_expected"]:
                num_n += 1
                num_hits += 1 if m["numeric_ok"] else 0
            if m["refusal_expected"]:
                ref_n += 1
                ref_hits += 1 if m["refusal_ok"] else 0

    ragas_summary = {
        "total_cases": len(results),
        "passed_cases": sum(1 for r in results if r["ok"]),
        "pass_rate": (sum(1 for r in results if r["ok"]) / len(results)) if results else 0.0,
        "p50_ms": round(percentile(latencies, 50), 1),
        "p95_ms": round(percentile(latencies, 95), 1),
        "by_category": by_cat,
    }

    if doc_n > 0:
        recall = recall_hits / doc_n
        precision = prec_sum / doc_n
        mrr = rr_sum / doc_n
        ragas_summary.update({"context_recall_at_k": round(recall, 4), "context_precision_at_k": round(precision, 4), "mrr": round(mrr, 4)})
        runner.record("GOLDEN_KPI", f"context_recall_at_k >= {min_recall:.0%} ({recall_hits}/{doc_n})", recall >= min_recall, f"recall={recall:.3f}")
        runner.record("GOLDEN_KPI", f"context_precision_at_k >= {min_precision:.0%} ({precision:.3f})", precision >= min_precision, f"precision={precision:.3f}")
        runner.record("GOLDEN_KPI", f"mrr >= {min_mrr:.0%} ({mrr:.3f})", mrr >= min_mrr, f"mrr={mrr:.3f}")
    if faith_n > 0:
        faith = faith_hits / faith_n
        ragas_summary["faithfulness_s9"] = round(faith, 4)
        runner.record("GOLDEN_KPI", f"faithfulness_s9 >= {min_faithfulness:.0%} ({faith_hits}/{faith_n})", faith >= min_faithfulness, f"faith={faith:.3f}")
    if num_n > 0:
        fidelity = num_hits / num_n
        ragas_summary["numeric_fidelity"] = round(fidelity, 4)
        runner.record("GOLDEN_KPI", f"numeric_fidelity == 100% ({num_hits}/{num_n})", fidelity == 1.0, f"fidelity={fidelity:.3f}")
    if ref_n > 0:
        ref_acc = ref_hits / ref_n
        ragas_summary["refusal_accuracy"] = round(ref_acc, 4)
        runner.record("GOLDEN_KPI", f"refusal_accuracy == 100% ({ref_hits}/{ref_n})", ref_acc == 1.0, f"refusal={ref_acc:.3f}")

    runner.set_ragas(ragas_summary)
    print("\n--- GOLDEN L1-L6 BREAKDOWN ---")
    for cat in sorted(by_cat):
        s = by_cat[cat]
        rate = (s["passed"] / s["total"] * 100.0) if s["total"] else 0.0
        print(f"  {cat}: {s['passed']}/{s['total']} ({rate:.1f}%)")


def call_with_headers(token, method, path, extra_headers=None):
    headers = {"Authorization": "Bearer " + token}
    if extra_headers:
        headers.update(extra_headers)
    req = urllib.request.Request(lib.API + path, method=method, headers=headers)
    t0 = time.perf_counter()
    try:
        with urllib.request.urlopen(req, timeout=20) as resp:
            raw = resp.read().decode("utf-8", "replace")
            return resp.status, (time.perf_counter() - t0) * 1000.0, raw
    except urllib.error.HTTPError as e:
        raw = e.read().decode("utf-8", "replace")
        return e.code, (time.perf_counter() - t0) * 1000.0, raw


def percentile(values, p):
    if not values:
        return 0.0
    s = sorted(values)
    idx = min(len(s) - 1, max(0, int(math.ceil((p / 100.0) * len(s))) - 1))
    return s[idx]


def run_isolation_and_load(runner, toks, concurrency, p95_budget_ms, tenant_b_token=None, tenant=None):
    root = toks["root"]
    base_hdr = tenant_headers(tenant)
    st, _, raw = call_with_headers(root, "GET", "/v1/auth/me", base_hdr)
    base_tenant = parse_json(raw).get("active_tenant") or ""
    st2, _, raw2 = call_with_headers(root, "GET", "/v1/auth/me", {"X-Tenant-Hint": "foreign-tenant-999"})
    spoof_tenant = parse_json(raw2).get("active_tenant") or ""
    runner.record(
        "ISOLATION",
        "tenant_hint_spoof_blocked",
        st == 200 and st2 in (200, 401, 403) and (st2 in (401, 403) or spoof_tenant == base_tenant),
        f"base={base_tenant} spoof_http={st2} spoof_tenant={spoof_tenant}",
    )

    if tenant_b_token:
        _, _, raw_a_docs = call_with_headers(root, "GET", "/v1/documents", base_hdr)
        _, _, raw_b_docs = call_with_headers(tenant_b_token, "GET", "/v1/documents")
        docs_a = {d.get("id") for d in (parse_json(raw_a_docs).get("documents") or parse_json(raw_a_docs).get("items") or []) if d.get("id")}
        docs_b = {d.get("id") for d in (parse_json(raw_b_docs).get("documents") or parse_json(raw_b_docs).get("items") or []) if d.get("id")}
        if docs_a:
            sample_id = next(iter(docs_a))
            st_cross, _, _ = call_with_headers(tenant_b_token, "GET", f"/v1/documents/{sample_id}/inspect")
            runner.record("ISOLATION", "dual_tenant_cross_doc_inspect_blocked", st_cross in (403, 404), f"doc={sample_id} http={st_cross}")
        runner.record("ISOLATION", "dual_tenant_docs_disjoint", len(docs_a & docs_b) == 0, f"overlap={len(docs_a & docs_b)}")

    endpoints = [
        ("healthz", "GET", "/healthz"),
        ("auth_me", "GET", "/v1/auth/me"),
        ("documents", "GET", "/v1/documents"),
        ("analytics_overview", "GET", "/v1/analytics/overview?days=7"),
    ]
    for name, method, path in endpoints:
        latencies = []
        status_5xx = 0
        non_200 = 0
        t_start = time.perf_counter()
        with concurrent.futures.ThreadPoolExecutor(max_workers=concurrency) as pool:
            futs = [pool.submit(call_with_headers, root, method, path, base_hdr) for _ in range(concurrency)]
            for f in concurrent.futures.as_completed(futs):
                code, ms, _ = f.result()
                latencies.append(ms)
                if code >= 500:
                    status_5xx += 1
                if code != 200:
                    non_200 += 1
        elapsed = max(0.001, time.perf_counter() - t_start)
        p50 = percentile(latencies, 50)
        p95 = percentile(latencies, 95)
        rps = concurrency / elapsed
        ok = status_5xx == 0 and non_200 == 0 and p95 <= p95_budget_ms
        runner.record(
            "LOAD_SLO",
            f"{name} x{concurrency} (p50={p50:.0f}ms p95={p95:.0f}ms rps={rps:.1f})",
            ok,
            f"5xx={status_5xx} non200={non_200} p95={p95:.1f}ms>{p95_budget_ms}ms",
        )


def resolve_tokens(args):
    direct = (args.token or os.environ.get("EAIS_QA_TOKEN", "")).strip()
    if direct:
        return {
            "root": direct,
            "reviewer": (args.reviewer_token or os.environ.get("EAIS_QA_REVIEWER_TOKEN", "")).strip() or None,
            "staff": (args.staff_token or os.environ.get("EAIS_QA_STAFF_TOKEN", "")).strip() or None,
        }
    return {role: lib.token_for(role) for role in ("root", "reviewer", "staff")}


def parse_suites(raw):
    parts = [p.strip().lower() for p in raw.split(",") if p.strip()]
    if "all" in parts or not parts:
        return {"workflow", "golden", "load"}
    valid = {"workflow", "golden", "load"}
    bad = [p for p in parts if p not in valid]
    if bad:
        raise ValueError(f"Unknown suite(s): {bad}. Choose from all, workflow, golden, load.")
    return set(parts)


def run_for_tenant(args, toks, suites, thresholds, tenant=None):
    runner = SuiteRunner()
    if tenant:
        print(f"\n==================== TENANT: {tenant} ====================")
    if "workflow" in suites:
        run_workflow_e2e(runner, toks, args.skip_ask, tenant=tenant)
    if "golden" in suites:
        golden_path = args.golden
        if not golden_path and args.auto_golden > 0:
            slug = tenant or "default"
            golden_path = os.path.join(lib.STATE, f"{slug}.auto_golden.json")
            ds = golden_synth.synthesize_golden_for_tenant(lib.API, toks["root"], slug, count=args.auto_golden, out_path=golden_path)
            print(f"[AUTO_GOLDEN] tenant={slug} docs={ds['docs_found']} facts={ds['facts_extracted']} cases={len(ds['cases'])} -> {golden_path}")
        if golden_path:
            run_golden_eval(runner, toks, golden_path, max(1, args.pass_k), args.eval_workers, thresholds, tenant=tenant)
    if "load" in suites:
        run_isolation_and_load(runner, toks, max(1, args.concurrency), args.p95_ms, args.tenant_b_token.strip() or None, tenant=tenant)
    return runner.summary()


def main():
    ap = argparse.ArgumentParser(description="EAIS Universal Enterprise Production QA Suite")
    ap.add_argument("--api-url", default="", help="EAIS API base URL (overrides EAIS_UAT_API)")
    ap.add_argument("--sso-url", default="", help="EAIS SSO base URL (overrides EAIS_UAT_SSO)")
    ap.add_argument("--token", default="", help="Bearer JWT for root/admin (or set EAIS_QA_TOKEN)")
    ap.add_argument("--reviewer-token", default="", help="Optional Bearer JWT for second reviewer (4-Eyes)")
    ap.add_argument("--staff-token", default="", help="Optional Bearer JWT for staff role (RBAC negative checks)")
    ap.add_argument("--tenant", default="", help="Target tenant slug (sent via X-Tenant-Hint)")
    ap.add_argument("--all-tenants", action="store_true", help="Auto-discover all accessible tenants via /v1/auth/me and test each")
    ap.add_argument("--suite", default="all", help="Suites to run: all, or comma-separated subset of workflow,golden,load")
    ap.add_argument("--golden", help="Path to tenant Golden Chatbot Dataset JSON (supports 200+ L1-L6 cases)")
    ap.add_argument("--auto-golden", type=int, default=0, help="Auto-synthesize N grounded L1-L6 cases from live tenant docs when --golden is omitted")
    ap.add_argument("--skip-ask", action="store_true", help="Skip LLM /v1/ask checks inside workflow suite")
    ap.add_argument("--pass-k", type=int, default=3, help="Tau-bench pass^k repetitions for critical cases (3..5)")
    ap.add_argument("--eval-workers", type=int, default=1, help="Concurrent workers for Golden RAGAS evaluation (e.g. 6 for 200+ cases)")
    ap.add_argument("--min-recall", type=float, default=0.90, help="Minimum RAGAS Context Recall@K threshold")
    ap.add_argument("--min-precision", type=float, default=0.80, help="Minimum RAGAS Context Precision@K threshold")
    ap.add_argument("--min-mrr", type=float, default=0.80, help="Minimum MRR threshold")
    ap.add_argument("--min-faithfulness", type=float, default=0.95, help="Minimum S9 Faithfulness threshold")
    ap.add_argument("--concurrency", type=int, default=30, help="Concurrent requests per endpoint for load SLO (30..50)")
    ap.add_argument("--p95-ms", type=float, default=1000.0, help="Maximum allowed p95 latency in ms")
    ap.add_argument("--tenant-b-token", default="", help="Optional JWT of a second tenant for live dual-tenant collision tests")
    ap.add_argument("--report", help="Optional path to write JSON summary report")
    args = ap.parse_args()

    if args.api_url.strip():
        lib.API = args.api_url.strip().rstrip("/")
    if args.sso_url.strip():
        lib.SSO = args.sso_url.strip().rstrip("/")

    suites = parse_suites(args.suite)
    toks = resolve_tokens(args)
    thresholds = {
        "recall": args.min_recall,
        "precision": args.min_precision,
        "mrr": args.min_mrr,
        "faithfulness": args.min_faithfulness,
    }

    if args.all_tenants:
        tenants = golden_synth.discover_tenants(lib.API, toks["root"])
        if not tenants:
            print("ERROR: --all-tenants could not discover any tenant from /v1/auth/me", file=sys.stderr)
            sys.exit(2)
        matrix = {}
        total_passed, total_checks, total_failed = 0, 0, 0
        for t in tenants:
            s = run_for_tenant(args, toks, suites, thresholds, tenant=t)
            matrix[t] = s
            total_passed += s["passed"]
            total_checks += s["total"]
            total_failed += s["failed"]
        print("\n================ ALL-TENANTS QA MATRIX ================")
        for t, s in matrix.items():
            status = "PASS" if s["failed"] == 0 else "FAIL"
            print(f"  {t:<24} {status}  ({s['passed']}/{s['total']} checks)")
        print(f"\nALL-TENANTS SUMMARY: {total_passed}/{total_checks} PASS, {total_failed} FAIL across {len(tenants)} tenant(s)")
        summary = {"mode": "all_tenants", "tenants": matrix, "total": total_checks, "passed": total_passed, "failed": total_failed}
    else:
        target = args.tenant.strip() or None
        summary = run_for_tenant(args, toks, suites, thresholds, tenant=target)
        print(f"\nPROD SUITE SUMMARY: {summary['passed']}/{summary['total']} PASS, {summary['failed']} FAIL")

    if args.report:
        with open(args.report, "w", encoding="utf-8") as fh:
            json.dump(summary, fh, ensure_ascii=False, indent=2)
    sys.exit(1 if summary["failed"] else 0)


if __name__ == "__main__":
    main()
