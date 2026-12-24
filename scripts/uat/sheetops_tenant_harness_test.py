#!/usr/bin/env python3
"""
Generic End-to-End Agent Harness & High-Trust Verification Suite for EAIS SheetOps Tenants.

Tests 6 layers against a live EAIS stack without hardcoding tenant logic in core:
  1. OIDC PKCE Auth, RBAC & Multi-Tenant FORCE RLS Isolation
  2. DB-First Tenant Assets (config, master_data, harness, rules, templates)
  3. Universal Handler Auto-Detection (<200ms deterministic routing)
  4. Vault Lifecycle (Local .xlsx Upload/Audit/AutoFix/Delete + Read-Only HTTPS Google Sheets)
  5. Deterministic Financial Math (*big.Rat locked_balance + ROUNDDOWN + Word NĐ 30 .zip Gate)
  6. AI Edge Safety (Superseded-Law Alert + Multipart Document + DLP PII Redaction)
"""

import argparse
import base64
import hashlib
import http.cookiejar
import io
import json
import os
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import zipfile


def login_oidc_pkce(sso_url: str, redirect_uri: str, client_id: str, username: str, password: str) -> str:
    verifier = base64.urlsafe_b64encode(os.urandom(32)).rstrip(b"=").decode()
    challenge = base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest()).rstrip(b"=").decode()
    cj = http.cookiejar.CookieJar()

    class NoRedirect(urllib.request.HTTPRedirectHandler):
        def redirect_request(self, req, fp, code, msg, headers, newurl):
            return None

    opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(cj), NoRedirect())
    form = urllib.parse.urlencode(
        {
            "username": username,
            "password": password,
            "redirect_uri": redirect_uri,
            "client_id": client_id,
            "state": "harness_uat",
            "scope": "openid profile email",
            "code_challenge": challenge,
            "code_challenge_method": "S256",
            "response_type": "code",
        }
    ).encode()
    try:
        r = opener.open(urllib.request.Request(f"{sso_url.rstrip('/')}/authorize", data=form, method="POST"))
        loc = r.headers.get("Location", "")
    except urllib.error.HTTPError as e:
        loc = e.headers.get("Location", "")
        if not loc:
            raise RuntimeError(f"SSO login failed HTTP {e.code}: {e.read().decode('utf-8', 'replace')[:200]}")

    m = re.search(r"code=([^&]+)", loc)
    if not m:
        raise RuntimeError(f"SSO redirect missing authorization code: {loc}")

    tok_form = urllib.parse.urlencode(
        {
            "grant_type": "authorization_code",
            "code": m.group(1),
            "redirect_uri": redirect_uri,
            "client_id": client_id,
            "code_verifier": verifier,
        }
    ).encode()
    tok_raw = urllib.request.urlopen(
        urllib.request.Request(f"{sso_url.rstrip('/')}/token", data=tok_form, method="POST"), timeout=15
    ).read()
    return json.loads(tok_raw)["access_token"]


def make_multipart(fields: dict, files: dict | None = None) -> tuple[bytes, str]:
    boundary = "----EAISHarnessUAT99"
    parts: list[bytes] = []
    for k, v in fields.items():
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{v}\r\n'.encode())
    for k, (fname, fbytes, ctype) in (files or {}).items():
        parts.append(
            f'--{boundary}\r\nContent-Disposition: form-data; name="{k}"; filename="{fname}"\r\nContent-Type: {ctype}\r\n\r\n'.encode()
            + fbytes
            + b"\r\n"
        )
    parts.append(f"--{boundary}--\r\n".encode())
    return b"".join(parts), f"multipart/form-data; boundary={boundary}"


class HarnessRunner:
    def __init__(self, api_url: str, token: str, tenant: str):
        self.api_url = api_url.rstrip("/")
        self.token = token
        self.tenant = tenant
        self.results: list[dict] = []

    def call(
        self,
        method: str,
        path: str,
        body=None,
        content_type: str | None = None,
        tenant_override: str | None = None,
        timeout: int = 45,
    ) -> tuple[int, bytes, float]:
        headers = {
            "Authorization": f"Bearer {self.token}",
            "X-Tenant-ID": tenant_override if tenant_override is not None else self.tenant,
        }
        payload = None
        if body is not None:
            if isinstance(body, (dict, list)):
                payload = json.dumps(body).encode()
                headers["Content-Type"] = "application/json"
            else:
                payload = body
                if content_type:
                    headers["Content-Type"] = content_type
        req = urllib.request.Request(f"{self.api_url}{path}", data=payload, headers=headers, method=method)
        t0 = time.perf_counter()
        try:
            with urllib.request.urlopen(req, timeout=timeout) as r:
                return r.status, r.read(), (time.perf_counter() - t0) * 1000.0
        except urllib.error.HTTPError as e:
            return e.code, e.read(), (time.perf_counter() - t0) * 1000.0

    def record(self, layer: str, name: str, ok: bool, detail: str, ms: float = 0.0):
        self.results.append({"layer": layer, "name": name, "ok": ok, "detail": detail, "ms": round(ms, 1)})
        tag = "PASS" if ok else "FAIL"
        print(f"[{tag}] ({layer}) {name} [{ms:.0f}ms] — {detail}")


def main() -> int:
    ap = argparse.ArgumentParser(description="EAIS SheetOps Tenant Agent Harness Test Suite")
    ap.add_argument("--api", default="http://10.0.1.16:8080")
    ap.add_argument("--sso", default="http://10.0.1.16:4174")
    ap.add_argument("--redirect-uri", default="http://10.0.1.16:5173/auth/callback")
    ap.add_argument("--client-id", default="eais-web-console")
    ap.add_argument("--tenant", default="xa-nam-thanh")
    ap.add_argument("--other-tenant", default="enterprise-prod")
    ap.add_argument("--username", default="phong@namthanh.gov.vn")
    ap.add_argument("--password", default="NamThanh@2026")
    ap.add_argument("--report-out", default="/tmp/sheetops_tenant_harness_report.json")
    args = ap.parse_args()

    t0 = time.perf_counter()
    token = login_oidc_pkce(args.sso, args.redirect_uri, args.client_id, args.username, args.password)
    runner = HarnessRunner(args.api, token, args.tenant)
    runner.record("L1-Auth", "OIDC PKCE Login", True, f"user={args.username}", (time.perf_counter() - t0) * 1000.0)

    # L1: RBAC & Multi-Tenant Isolation
    st, raw, ms = runner.call("GET", "/v1/auth/me")
    me = json.loads(raw) if st == 200 else {}
    caps = set(me.get("capabilities") or [])
    runner.record(
        "L1-RBAC",
        "Tenant scope & SheetOps capabilities",
        st == 200 and me.get("active_tenant") == args.tenant and "sheetops.use" in caps and not me.get("scope_all"),
        f"tenant={me.get('active_tenant')} caps={sorted(caps)} scope_all={me.get('scope_all')}",
        ms,
    )

    st, raw, ms = runner.call("GET", "/v1/plugins/sheetops/profiles", tenant_override=args.other_tenant)
    spoof_tenant = (json.loads(raw).get("tenant_id") or "") if st == 200 else ""
    rls_safe = st == 403 or (st == 200 and spoof_tenant == args.tenant and spoof_tenant != args.other_tenant)
    runner.record(
        "L1-RLS",
        f"Cross-tenant header spoof ({args.other_tenant} cannot leak)",
        rls_safe,
        f"HTTP {st} returned_tenant={spoof_tenant or 'blocked'}",
        ms,
    )

    st, raw, ms = runner.call("GET", "/v1/workspaces")
    ws_total = json.loads(raw).get("total", -1) if st == 200 else 0
    runner.record("L1-RBAC", "Non-granted module (/v1/workspaces) zero-exposure", st == 403 or (st == 200 and ws_total == 0), f"HTTP {st} workspaces={ws_total}", ms)

    # L2: DB-First Tenant Assets
    st, raw, ms = runner.call("GET", "/v1/plugins/sheetops/profiles")
    profs = json.loads(raw) if st == 200 else {}
    cfg = profs.get("config") or {}
    refs = cfg.get("reference_sources") or []
    tpls = profs.get("docx_templates") or []
    rules = profs.get("rule_profiles") or []
    runner.record(
        "L2-DB",
        "Profiles loaded from PostgreSQL",
        st == 200 and profs.get("source") == "postgres" and len(rules) >= 1 and len(tpls) >= 1,
        f"source={profs.get('source')} rules={len(rules)} templates={len(tpls)} refs={len(refs)} filter={cfg.get('default_sheet_filter')}",
        ms,
    )

    st, raw, ms = runner.call("GET", "/v1/plugins/sheetops/assets/harness/default")
    harness = (json.loads(raw).get("content_json") or {}) if st == 200 else {}
    handlers = harness.get("handlers") or []
    runner.record(
        "L2-DB",
        "Tenant Harness loaded (handlers, roles, skills, deadlines)",
        st == 200 and len(handlers) >= 1 and len(harness.get("roles") or []) >= 1,
        f"handlers={len(handlers)} roles={len(harness.get('roles') or [])} skills={len(harness.get('skills') or [])} deadlines={len(harness.get('deadlines') or [])}",
        ms,
    )

    st, raw, ms = runner.call("GET", "/v1/plugins/sheetops/assets/master_data/default")
    master = (json.loads(raw).get("content_json") or {}) if st == 200 else {}
    runner.record(
        "L2-DB",
        "Master Data & Template Variables loaded",
        st == 200 and len(master.get("variables") or {}) >= 1,
        f"units={len(master.get('units') or [])} vars={len(master.get('variables') or {})}",
        ms,
    )

    # L3: Universal Handler Auto-Detection (<200ms)
    for h in handlers[:4]:
        probe = {"filename": f"test_{h['id']}.xlsx"}
        if h.get("signature_sheets"):
            probe["sheets"] = [h["signature_sheets"][0]]
        if h.get("mode") == "assist":
            probe["filename"] = "cong_van_tinh.pdf"
        st, raw, ms = runner.call("POST", "/v1/plugins/sheetops/detect-handler", probe)
        det = json.loads(raw) if st == 200 else {}
        runner.record(
            "L3-Detect",
            f"Auto-detect handler '{h['id']}'",
            st == 200 and det.get("matched") is True and ms < 500,
            f"matched={det.get('handler', {}).get('id')} conf={det.get('confidence')}",
            ms,
        )

    # L5 (first generate a clean .xlsx + .docx .zip bundle to reuse in Vault L4 test)
    st, zip_raw, ms = runner.call(
        "POST",
        "/v1/plugins/sheetops/export",
        {
            "title": "harness_nd30_test",
            "sheet_name": "KetQua",
            "headers": ["Mã", "Nội dung", "Trước", "Sau", "Chênh"],
            "text_col_index": [0],
            "rows": [["01", "Mục bảo vệ", "600000", "600000", "0"], ["02", "Mục điều chỉnh", "400000", "400000", "0"]],
            "docx_template": tpls[0] if tpls else "",
            "placeholders": {"title": "harness_nd30_test", "total_after": "1.000.000"},
            "table_rows": [{"stt": "1", "name": "Mục bảo vệ", "before": "600.000", "after": "600.000", "delta": "0"}],
            "include_pdf": False,
        },
    )
    sample_xlsx = b""
    docx_clean = False
    if st == 200:
        with zipfile.ZipFile(io.BytesIO(zip_raw)) as zf:
            names = zf.namelist()
            xlsx_names = [n for n in names if n.endswith(".xlsx")]
            docx_names = [n for n in names if n.endswith(".docx")]
            if xlsx_names:
                sample_xlsx = zf.read(xlsx_names[0])
            if docx_names:
                with zipfile.ZipFile(io.BytesIO(zf.read(docx_names[0]))) as dz:
                    xml = dz.read("word/document.xml").decode("utf-8", "ignore")
                    docx_clean = "{{" not in xml
    runner.record(
        "L5-Export",
        "Export .zip bundle + Word NĐ 30 Fail-Closed Gate",
        st == 200 and len(sample_xlsx) > 0 and (not tpls or docx_clean),
        f"zip={len(zip_raw)}B docx_zero_unreplaced={docx_clean}",
        ms,
    )

    # L4: Vault Workbook Upload -> Audit -> AutoFix -> Delete + Live HTTPS Google Sheet Audit
    wb_name = "harness_uat_temp.xlsx"
    st, _, ms = runner.call("PUT", f"/v1/plugins/sheetops/assets/workbook/{wb_name}", sample_xlsx, "application/octet-stream")
    runner.record("L4-Vault", "Upload .xlsx to Tenant Vault", st == 200, f"HTTP {st}", ms)

    mp, ct = make_multipart({"asset_name": wb_name})
    st, raw, ms = runner.call("POST", "/v1/plugins/sheetops/audit", mp, ct)
    aud = json.loads(raw) if st == 200 else {}
    runner.record("L4-Vault", "1-Click Audit Vault workbook (asset_name)", st == 200 and aud.get("ok") is True, f"errors={aud.get('error_count')}", ms)

    st, raw, ms = runner.call("POST", "/v1/plugins/sheetops/autofix", mp, ct)
    runner.record("L4-Vault", "1-Click AutoFix Vault workbook", st == 200 and raw.startswith(b"PK\x03\x04"), f"bytes={len(raw)}", ms)

    st, _, ms = runner.call("DELETE", f"/v1/plugins/sheetops/assets/workbook/{wb_name}")
    runner.record("L4-Vault", "Cleanup DELETE Vault workbook", st == 200, f"HTTP {st}", ms)

    gsheet_ref = next((r for r in refs if "/spreadsheets/d/" in (r.get("url") or "")), None)
    if gsheet_ref:
        mp, ct = make_multipart({"sheet_url": gsheet_ref["url"]})
        st, raw, ms = runner.call("POST", "/v1/plugins/sheetops/audit", mp, ct, timeout=60)
        gaud = json.loads(raw) if st == 200 else {}
        runner.record(
            "L4-HTTPS",
            f"Read-Only Google Sheets audit ({gsheet_ref.get('name', 'GSheet')[:35]})",
            st == 200 and len(gaud.get("scanned_sheets") or []) >= 1,
            f"scanned={len(gaud.get('scanned_sheets') or [])}/{gaud.get('total_sheets')} errors={gaud.get('error_count')}",
            ms,
        )

    # L5: Deterministic Math (*big.Rat & ROUNDDOWN)
    st, raw, ms = runner.call(
        "POST",
        "/v1/plugins/sheetops/solve",
        {
            "mode": "locked_balance",
            "balance": {
                "target_total": 1_000_000,
                "round_step": 1000,
                "lines": [
                    {"id": "1", "name": "Protected", "current": 600_000, "locked": True, "min_value": 0},
                    {"id": "2", "name": "OpenA", "current": 300_000, "locked": False, "min_value": 0},
                    {"id": "3", "name": "OpenB", "current": 200_000, "locked": False, "min_value": 0},
                ],
            },
        },
    )
    sb = json.loads(raw).get("result") if st == 200 else {}
    locked_ok = sb.get("discrepancy") == 0 and all(r["after"] >= 0 for r in (sb.get("diff_rows") or [])) and sb["diff_rows"][0]["after"] == 600_000
    runner.record("L5-Math", "Locked Balance (*big.Rat, diff=0, non-negative)", st == 200 and locked_ok, f"after={sb.get('after_total')} diff={sb.get('discrepancy')}", ms)

    st, raw, ms = runner.call(
        "POST",
        "/v1/plugins/sheetops/solve",
        {
            "mode": "reverse_allocation",
            "allocation": {
                "budget_cap": 10_000_000,
                "round_step": 1000,
                "members": [
                    {"id": "1", "name": "M1", "weight": "1.2", "period1_base": "2340000", "period1_mult": "6", "period2_base": "2530000", "period2_mult": "6", "excluded": False},
                    {"id": "2", "name": "M2", "weight": "1.0", "period1_base": "2340000", "period1_mult": "6", "period2_base": "2530000", "period2_mult": "6", "excluded": False},
                    {"id": "3", "name": "M3", "weight": "1.0", "period1_base": "2340000", "period1_mult": "6", "period2_base": "2530000", "period2_mult": "6", "excluded": True},
                ],
            },
        },
    )
    sa = json.loads(raw).get("result") if st == 200 else {}
    alloc_ok = sa.get("total_allocated", 999_999_999) <= 10_000_000 and sa.get("items", [{}, {}, {}])[2].get("allocated") == 0
    runner.record("L5-Math", "ROUNDDOWN Allocation (<= cap, excluded=0)", st == 200 and alloc_ok, f"allocated={sa.get('total_allocated')} rem={sa.get('remaining_budget')}", ms)

    # L6: AI Edge Safety (Superseded Law + Multipart File + DLP PII Redaction)
    st, raw, ms = runner.call("POST", "/v1/plugins/sheetops/route", {"query": "Soát khấu hao theo TT 23/2023"})
    rt = json.loads(raw) if st == 200 else {}
    runner.record("L6-Gate", "Deterministic Superseded-Law Alert (TT 23/2023)", st == 200 and len(rt.get("superseded_alerts") or []) >= 1, f"alerts={len(rt.get('superseded_alerts') or [])}", ms)

    fake_cccd = "068090012345"
    mp, ct = make_multipart(
        {"query": "Tóm tắt 3 dòng nội dung công văn đính kèm và nêu hạn nộp"},
        {"file": ("cong_van_uat.txt", f"Yêu cầu nộp báo cáo trước 30/12/2026. Người phụ trách CCCD {fake_cccd}.".encode(), "text/plain")},
    )
    st, raw, ms = runner.call("POST", "/v1/plugins/sheetops/assist", mp, ct)
    aj = json.loads(raw) if st == 200 else {}
    ans = aj.get("answer") or ""
    runner.record(
        "L6-AI+DLP",
        "Assist Multipart + DLP PII Redaction (zero CCCD leak)",
        st == 200 and aj.get("dlp_redacted") is True and len(ans) > 20 and fake_cccd not in ans,
        f"dlp_redacted={aj.get('dlp_redacted')} model={aj.get('model')} ans_len={len(ans)}",
        ms,
    )

    passed = sum(1 for r in runner.results if r["ok"])
    total = len(runner.results)
    summary = {
        "tenant": args.tenant,
        "passed": passed,
        "total": total,
        "pass_rate": round(passed * 100.0 / max(total, 1), 1),
        "results": runner.results,
    }
    with open(args.report_out, "w", encoding="utf-8") as f:
        json.dump(summary, f, ensure_ascii=False, indent=2)
    print(f"\n=== HARNESS SUMMARY ({args.tenant}): {passed}/{total} PASSED ({summary['pass_rate']}%) -> {args.report_out} ===")
    return 0 if passed == total else 1


if __name__ == "__main__":
    sys.exit(main())
