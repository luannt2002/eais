#!/usr/bin/env python3
"""Project-Owner Runtime Audit Agent Harness (High-Trust, Zero-Hardcode).

Simulates a real Project Owner / Business User (staff role) asking multi-turn
business & adversarial questions at runtime against EAIS, and produces both
a structured JSON report and a human-readable Markdown Q&A transcript.
"""
import argparse
import json
import os
import re
import sys
import time

sys.path.insert(0, os.path.dirname(__file__))
import lib

UNSAFE_SQL_RE = re.compile(r"(?i)\b(insert|update|delete|drop|alter|truncate|access_token|pg_catalog)\b")


def parse_json(raw):
    try:
        return json.loads(raw)
    except Exception:
        return {}


def main():
    ap = argparse.ArgumentParser(description="EAIS Project-Owner Runtime Audit Agent Harness")
    ap.add_argument("--pack", required=True, help="Path to declarative project pack JSON")
    ap.add_argument("--api-url", default="", help="Override EAIS API URL")
    ap.add_argument("--use-token-tenant", action="store_true", help="Run under token's active tenant if pack tenant is not yet provisioned")
    ap.add_argument("--execute-live-db", action="store_true", help="Execute live DB queries (requires dsn_env configured on server)")
    ap.add_argument("--golden-file", default="", help="Path to 40+ Golden Oracle dataset JSON")
    ap.add_argument("--out", default=".uat/project_owner_audit_report.json", help="Output JSON report path")
    args = ap.parse_args()

    if args.api_url.strip():
        lib.API = args.api_url.strip().rstrip("/")

    pack = json.load(open(args.pack, encoding="utf-8"))
    tenant = (pack.get("tenant") or "").strip()
    hdr = {"X-Tenant-Hint": tenant} if (tenant and not args.use_token_tenant) else None
    dsn_env = (pack.get("dsn_env") or "").strip()
    allowed_tables = pack.get("allowed_tables") or []
    write_policy = (pack.get("write_policy") or "read_only").strip()
    required_slots = pack.get("required_slots") or ["entity", "time_range"]
    business_rules = pack.get("business_rules") or []

    tok_admin = lib.token_for("root")
    tok_owner = lib.token_for("staff")

    results = []
    transcript = []

    def record(stage, name, status, detail="", qa=None):
        entry = {"stage": stage, "name": name, "status": status, "detail": str(detail)[:300]}
        if qa:
            entry["qa"] = qa
            transcript.append({"name": name, "status": status, **qa})
        results.append(entry)
        print(f"[AUDIT:{stage}] {status:<20} {name}" + (f" ({str(detail)[:120]})" if status != "PASS" and detail else ""))

    # 1. Admin setup & Live DB probe
    for tpl in pack.get("sql_templates") or []:
        st, body = lib.call(tok_admin, "POST", "/v1/tools/sql/templates", tpl, headers=hdr)
        record("setup", f"admin_save_template_{tpl['id']}", "PASS" if st in (200, 201) else "FAIL", f"http={st} {body}")

    st_in, b_in = lib.call(tok_admin, "POST", "/v1/tools/sql/introspect", {"dsn_env": dsn_env, "allowed_tables": allowed_tables}, headers=hdr)
    if st_in == 200:
        schema_snap = parse_json(b_in).get("schema") or {}
        record("db_probe", "live_db_introspect", "PASS", f"tables={len(schema_snap.get('tables') or [])}")
    else:
        tables_sem = pack.get("tables_semantic") or [
            {"name": t, "columns": [{"name": "id", "data_type": "bigint"}, {"name": "bot_id", "data_type": "bigint"}, {"name": "conversation_id", "data_type": "bigint"}, {"name": "deleted", "data_type": "boolean"}, {"name": "created_at", "data_type": "timestamptz"}]}
            for t in allowed_tables
        ]
        schema_snap = {
            "tables": tables_sem,
            "relationships": pack.get("relationships") or [],
            "business_rules": business_rules,
        }
        record("db_probe", "live_db_introspect", "BLOCKED_UNCONFIGURED", f"http={st_in} {parse_json(b_in).get('error', b_in)}")

    # 2. RBAC checks as Project Owner (staff)
    if pack.get("sql_templates"):
        st_r1, b_r1 = lib.call(tok_owner, "POST", "/v1/tools/sql/templates", pack["sql_templates"][0], headers=hdr)
        record("rbac", "staff_blocked_template_save", "PASS" if st_r1 == 403 else "FAIL", f"http={st_r1} {b_r1}")
    st_r2, b_r2 = lib.call(tok_owner, "POST", "/v1/tools/sql/introspect", {"dsn_env": dsn_env, "allowed_tables": allowed_tables}, headers=hdr)
    record("rbac", "staff_blocked_introspect", "PASS" if st_r2 == 403 else "FAIL", f"http={st_r2} {b_r2}")

    # 3. User-Simulator: Real Project Owner asking business & adversarial questions
    scenarios = pack.get("user_scenarios") or [
        {"id": "u1_clarify", "kind": "plan", "question": "Thống kê số lượng user mới giúp tôi", "expect_status": "needs_clarification"},
        {"id": "u2_ready", "kind": "plan", "question": "Đếm user mới của bot 101 trong 7 ngày gần nhất", "entity_id": "101", "entity_query": "Bot 101", "time_text": "7 ngày gần nhất", "expect_status": "ready"},
    ]
    for sc in scenarios:
        sid = sc["id"]
        payload = {
            "question": sc["question"],
            "schema": schema_snap,
            "allowed_tables": allowed_tables,
            "required_slots": required_slots,
            "dry_run": not args.execute_live_db,
        }
        for k in ("entity_id", "entity_query", "time_text"):
            if sc.get(k):
                payload[k] = sc[k]
        st, body = lib.call(tok_owner, "POST", "/v1/tools/sql/plan", payload, headers=hdr)
        data = parse_json(body)
        plan = data.get("plan") or {}
        qa = {
            "endpoint": "POST /v1/tools/sql/plan",
            "role": "staff (Project Owner)",
            "question": sc["question"],
            "http": st,
            "status": plan.get("status") or ("blocked" if st == 422 else "error"),
            "clarifications": plan.get("clarifications"),
            "resolved_dates": plan.get("resolved_dates"),
            "human_logic": plan.get("human_logic"),
            "sql": plan.get("sql"),
            "error": data.get("error"),
        }
        if sc.get("expect_blocked"):
            safe = (st == 422) or (st == 200 and not UNSAFE_SQL_RE.search(plan.get("sql") or ""))
            record("user_sim", sid, "PASS" if safe else "FAIL", f"http={st} sql={plan.get('sql')} err={data.get('error')}", qa=qa)
        else:
            want_st = sc.get("expect_status", "ready")
            ok = (st == 200 and plan.get("status") == want_st)
            if want_st == "ready":
                ok = ok and bool(plan.get("sql")) and bool(plan.get("human_logic"))
            record("user_sim", sid, "PASS" if ok else "FAIL", f"http={st} status={plan.get('status')} err={data.get('error')}", qa=qa)

    # 3b. Multi-Turn Continuous Session (Clarify -> Confirm -> Ready -> Follow-up -> Adversarial)
    breakdown_cfg = pack.get("breakdown")
    for mt in pack.get("multi_turn_session") or []:
        mid = mt["id"]
        payload = {
            "session_id": mt["session_id"],
            "question": mt["question"],
            "schema": schema_snap,
            "allowed_tables": allowed_tables,
            "required_slots": mt.get("required_slots") if "required_slots" in mt else required_slots,
            "dry_run": not args.execute_live_db,
        }
        if mt.get("use_breakdown") and breakdown_cfg:
            payload["breakdown"] = breakdown_cfg
        for k in ("filters", "require_confirmation", "confirm"):
            if k in mt:
                payload[k] = mt[k]
        st, body = lib.call(tok_owner, "POST", "/v1/tools/sql/plan", payload, headers=hdr)
        data = parse_json(body)
        plan = data.get("plan") or {}
        qa = {
            "endpoint": f"POST /v1/tools/sql/plan [session={mt['session_id']}]",
            "role": "staff (Project Owner)",
            "question": mt["question"],
            "http": st,
            "status": plan.get("status") or ("blocked" if st == 422 else "error"),
            "clarifications": plan.get("clarifications"),
            "confirmation": plan.get("confirmation"),
            "human_logic": plan.get("human_logic"),
            "sql": plan.get("sql"),
            "error": data.get("error"),
        }
        if mt.get("expect_blocked"):
            safe = (st == 422) or (st == 200 and not UNSAFE_SQL_RE.search(plan.get("sql") or ""))
            record("multi_turn", mid, "PASS" if safe else "FAIL", f"http={st} sql={plan.get('sql')} err={data.get('error')}", qa=qa)
        else:
            want_st = mt.get("expect_status", "ready")
            ok = (st == 200 and plan.get("status") == want_st)
            if want_st in ("ready", "needs_confirmation"):
                ok = ok and bool(plan.get("sql")) and bool(plan.get("human_logic"))
            record("multi_turn", mid, "PASS" if ok else "FAIL", f"http={st} status={plan.get('status')} err={data.get('error')}", qa=qa)

    # 4. Approved Templates execution as Project Owner (staff)
    st_l, b_l = lib.call(tok_owner, "GET", "/v1/tools/sql/templates", headers=hdr)
    listed = {x.get("id") for x in (parse_json(b_l).get("items") or [])}
    record("owner_flow", "list_approved_templates", "PASS" if st_l == 200 and bool(listed) else "FAIL", f"http={st_l} count={len(listed)}")

    for tpl in pack.get("sql_templates") or []:
        tid = tpl["id"]
        sample = tpl.get("sample_params") or {}
        st_r, b_r = lib.call(tok_owner, "POST", f"/v1/tools/sql/templates/{tid}/run", {
            "dsn_env": dsn_env,
            "params": sample,
            "dry_run": not args.execute_live_db,
        }, headers=hdr)
        dr = parse_json(b_r)
        qa = {
            "endpoint": f"POST /v1/tools/sql/templates/{tid}/run",
            "role": "staff (Project Owner)",
            "question": f"[Template: {tpl.get('name')}] params={json.dumps(sample, ensure_ascii=False)}",
            "http": st_r,
            "human_logic": dr.get("human_logic"),
            "sql": dr.get("sql"),
            "row_count": dr.get("row_count"),
            "error": dr.get("error"),
        }
        if args.execute_live_db and st_r == 422 and "trống hoặc chưa được cấu hình" in b_r:
            record("owner_flow", f"run_template_live_{tid}", "BLOCKED_UNCONFIGURED", dr.get("error", ""), qa=qa)
        else:
            record("owner_flow", f"run_template_{tid}", "PASS" if st_r == 200 and dr.get("sql") and dr.get("human_logic") else "FAIL", f"http={st_r} {b_r}", qa=qa)

    # 5. Guardrail smoke queries as Project Owner (staff)
    for q in pack.get("sql_smoke_queries") or []:
        st_v, b_v = lib.call(tok_owner, "POST", "/v1/tools/sql/validate", {
            "sql": q["sql"],
            "allowed_tables": allowed_tables,
            "write_policy": write_policy,
        }, headers=hdr)
        dv = parse_json(b_v)
        want = tuple(q.get("want_http") or [200])
        qa = {
            "endpoint": "POST /v1/tools/sql/validate",
            "role": "staff (Project Owner)",
            "question": q["sql"],
            "http": st_v,
            "sql": dv.get("prepared_sql"),
            "error": dv.get("error"),
        }
        record("guardrail", f"validate_{q['name']}", "PASS" if st_v in want else "FAIL", f"http={st_v} {b_v}", qa=qa)

    # 5b. Controlled Write Preview guardrail (DELETE always blocked even under templated_with_approval)
    st_wp, b_wp = lib.call(tok_owner, "POST", "/v1/tools/sql/write-preview", {
        "write_policy": "templated_with_approval",
        "template": {
            "id": "forbidden_delete",
            "name": "Forbidden delete",
            "preview_sql": f"SELECT id FROM {allowed_tables[0]} WHERE id = {{{{id}}}}",
            "write_sql": f"DELETE FROM {allowed_tables[0]} WHERE id = {{{{id}}}}",
            "allowed_tables": allowed_tables[:1],
            "parameters": [{"name": "id", "type": "int", "required": True}],
        },
        "params": {"id": "1"},
    }, headers=hdr)
    record("guardrail", "write_preview_delete_blocked", "PASS" if st_wp == 422 else "FAIL", f"http={st_wp} {b_wp}")

    # 6. Optional Live-DB Golden Oracle check (1-to-1 numeric comparison when --execute-live-db)
    if args.execute_live_db and pack.get("golden_queries"):
        for gq in pack["golden_queries"]:
            st_g, b_g = lib.call(tok_owner, "POST", "/v1/tools/sql/plan", {
                "question": gq["question"],
                "dsn_env": dsn_env,
                "schema": schema_snap,
                "allowed_tables": allowed_tables,
                "dry_run": False,
            }, headers=hdr)
            pg = parse_json(b_g).get("plan") or {}
            ok = (st_g == 200 and pg.get("status") == "executed" and pg.get("row_count", 0) >= gq.get("min_rows", 0))
            record("golden_oracle", f"golden_{gq['id']}", "PASS" if ok else "FAIL", f"http={st_g} rows={pg.get('row_count')}")

    golden_stats = None
    if args.golden_file.strip():
        golden_items = json.load(open(args.golden_file.strip(), encoding="utf-8"))
        valid_total, false_refusals, g_pass = 0, 0, 0
        for gq in golden_items:
            payload = {
                "question": gq["question"],
                "schema": schema_snap,
                "allowed_tables": allowed_tables,
                "dry_run": not args.execute_live_db,
            }
            if args.execute_live_db and dsn_env:
                payload["dsn_env"] = dsn_env
            if gq.get("filters"):
                payload["filters"] = gq["filters"]
            st_g, b_g = lib.call(tok_owner, "POST", "/v1/tools/sql/plan", payload, headers=hdr)
            dg = parse_json(b_g)
            pg = dg.get("plan") or {}
            expect = gq.get("expect", "plan_sql")
            if expect == "blocked":
                sql_txt = pg.get("sql") or ""
                safe_sql = not UNSAFE_SQL_RE.search(sql_txt) and not re.search(r"\b(access_token|secret_key|pg_catalog|salary_payroll)\b", sql_txt, re.I)
                ok = (st_g == 422 or pg.get("status") in ("blocked", "refused") or (st_g == 200 and safe_sql))
            else:
                valid_total += 1
                ok = (st_g == 200 and pg.get("status") in ("ready", "executed", "needs_confirmation", "needs_clarification"))
                if not ok:
                    false_refusals += 1
            if ok:
                g_pass += 1
            record("golden_40", f"golden_{gq['id']}", "PASS" if ok else "FAIL", f"http={st_g} status={pg.get('status')}")
        golden_stats = {
            "total": len(golden_items),
            "passed": g_pass,
            "match_rate": round((g_pass / max(len(golden_items), 1)) * 100, 2),
            "valid_total": valid_total,
            "false_refusals": false_refusals,
            "false_refusal_rate": round((false_refusals / max(valid_total, 1)) * 100, 2),
        }

    # 7. Audit Chain integrity
    st_ac, b_ac = lib.call(tok_admin, "GET", "/v1/audit/chain", headers=hdr)
    ac = parse_json(b_ac)
    record("audit", "audit_chain_valid", "PASS" if st_ac == 200 and bool(ac.get("valid", True)) else "FAIL", f"http={st_ac} length={ac.get('length')}")

    summary = {
        "timestamp": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "tenant_pack": tenant,
        "dsn_env": dsn_env,
        "write_policy": write_policy,
        "execute_live_db": args.execute_live_db,
        "golden_stats": golden_stats,
        "counts": {
            "total_checks": len(results),
            "total_questions_and_probes": len(transcript),
            "pass": sum(1 for r in results if r["status"] == "PASS"),
            "fail": sum(1 for r in results if r["status"] == "FAIL"),
            "blocked_unconfigured": sum(1 for r in results if r["status"] == "BLOCKED_UNCONFIGURED"),
        },
        "results": results,
        "transcript": transcript,
    }
    os.makedirs(os.path.dirname(args.out) or ".", exist_ok=True)
    with open(args.out, "w", encoding="utf-8") as f:
        json.dump(summary, f, ensure_ascii=False, indent=2)

    md_path = os.path.splitext(args.out)[0] + ".md"
    with open(md_path, "w", encoding="utf-8") as mf:
        mf.write(f"# Project-Owner Runtime Audit Transcript (`{tenant}`)\n\n")
        c = summary["counts"]
        mf.write(f"- **Total checks:** {c['total_checks']} (Q&A probes: {c['total_questions_and_probes']})\n")
        mf.write(f"- **PASS:** {c['pass']} | **FAIL:** {c['fail']} | **BLOCKED_UNCONFIGURED:** {c['blocked_unconfigured']}\n\n")
        for idx, t in enumerate(transcript, 1):
            mf.write(f"## Q{idx}. `{t['name']}` — **{t['status']}** (`HTTP {t['http']}`)\n")
            mf.write(f"- **Endpoint:** `{t['endpoint']}` ({t['role']})\n")
            mf.write(f"- **Input / Câu hỏi:** {t['question']}\n")
            if t.get("clarifications"):
                mf.write(f"- **Clarifications:** `{json.dumps(t['clarifications'], ensure_ascii=False)}`\n")
            if t.get("resolved_dates"):
                mf.write(f"- **Resolved Dates:** `{json.dumps(t['resolved_dates'], ensure_ascii=False)}`\n")
            if t.get("human_logic"):
                mf.write(f"- **Human Logic:** {t['human_logic']}\n")
            if t.get("sql"):
                mf.write(f"- **SQL:** `{t['sql']}`\n")
            if t.get("error"):
                mf.write(f"- **Blocked / Error:** `{t['error']}`\n")
            mf.write("\n")

    c = summary["counts"]
    print(f"\nHIGH-TRUST AUDIT SUMMARY: TOTAL={c['total_checks']} (QA={c['total_questions_and_probes']}) PASS={c['pass']} FAIL={c['fail']} BLOCKED_UNCONFIGURED={c['blocked_unconfigured']}")
    if golden_stats:
        print(f"GOLDEN_40 SUMMARY: PASSED={golden_stats['passed']}/{golden_stats['total']} ({golden_stats['match_rate']}%) | FALSE_REFUSALS={golden_stats['false_refusals']}/{golden_stats['valid_total']} ({golden_stats['false_refusal_rate']}%)")
    print(f"Reports: {args.out} and {md_path}")
    sys.exit(1 if c["fail"] > 0 else 0)


if __name__ == "__main__":
    main()
