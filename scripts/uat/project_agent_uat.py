#!/usr/bin/env python3
"""Generic Project DB Agent Pack UAT Runner (0% hardcoded tenant/workspace logic).

Reads any declarative project pack JSON (--pack) containing:
  - tenant, dsn_env, write_policy, allowed_tables, entity_lookup, business_rules
  - sql_templates[] (human_logic_template, sql_template, parameters)
  - sql_smoke_queries[] (valid SELECTs & forbidden attacks)

Verifies end-to-end against live EAIS API:
  1. Validates pack SQL queries via SQLGuard with allowed_tables + write_policy (POST /v1/tools/sql/validate)
  2. Registers reusable parameterized SQL templates (POST /v1/tools/sql/templates)
  3. Lists saved templates (GET /v1/tools/sql/templates)
  4. Renders templates with relative Vietnamese dates (POST /v1/tools/sql/templates/{id}/run)
  5. Proves missing required param & SQLi parameter injection are blocked with HTTP 422
  6. Verifies Audit Chain integrity (GET /v1/audit/chain)
"""
import argparse
import json
import os
import sys

sys.path.insert(0, os.path.dirname(__file__))
import lib


def parse_json(raw):
    try:
        return json.loads(raw)
    except Exception:
        return {}


def main():
    ap = argparse.ArgumentParser(description="EAIS Generic Project Agent Pack UAT Runner")
    ap.add_argument("--pack", required=True, help="Path to declarative project pack JSON")
    ap.add_argument("--api-url", default="", help="Override EAIS API URL")
    ap.add_argument("--token", default="", help="Override Bearer JWT (or EAIS_QA_TOKEN)")
    ap.add_argument("--use-token-tenant", action="store_true", help="Omit X-Tenant-Hint and run under the token's active tenant")
    ap.add_argument("--execute-live-db", action="store_true", help="Execute against live dsn_env (default: dry_run=true)")
    args = ap.parse_args()

    if args.api_url.strip():
        lib.API = args.api_url.strip().rstrip("/")
    tok = (args.token or os.environ.get("EAIS_QA_TOKEN", "")).strip() or lib.token_for("root")
    pack = json.load(open(args.pack, encoding="utf-8"))
    tenant = (pack.get("tenant") or "").strip()
    hdr = {"X-Tenant-Hint": tenant} if (tenant and not args.use_token_tenant) else None
    allowed_tables = pack.get("allowed_tables") or []
    write_policy = (pack.get("write_policy") or "read_only").strip()

    checks = []

    def rec(name, ok, detail=""):
        checks.append((name, bool(ok), str(detail)[:160]))
        print(f"[PROJECT_AGENT] {'PASS' if ok else 'FAIL'}  {name}" + (f" ({str(detail)[:120]})" if not ok and detail else ""))

    for q in pack.get("sql_smoke_queries") or []:
        payload = {"sql": q["sql"], "allowed_tables": allowed_tables, "write_policy": write_policy}
        st, body = lib.call(tok, "POST", "/v1/tools/sql/validate", payload, headers=hdr)
        want = tuple(q.get("want_http") or [200])
        rec(f"sql_validate_{q['name']}", st in want, f"http={st} {body}")

    for tpl in pack.get("sql_templates") or []:
        tid = tpl["id"]
        st, body = lib.call(tok, "POST", "/v1/tools/sql/templates", tpl, headers=hdr)
        rec(f"template_save_{tid}", st in (200, 201), f"http={st} {body}")

        sample_params = tpl.get("sample_params") or {}
        run_payload = {
            "dsn_env": pack.get("dsn_env", ""),
            "params": sample_params,
            "dry_run": not args.execute_live_db,
        }
        st_r, b_r = lib.call(tok, "POST", f"/v1/tools/sql/templates/{tid}/run", run_payload, headers=hdr)
        data_r = parse_json(b_r)
        rec(f"template_run_{tid}", st_r == 200 and bool(data_r.get("sql")) and bool(data_r.get("human_logic")), f"http={st_r} {b_r}")

        first_param = (tpl.get("parameters") or [{}])[0].get("name")
        if first_param:
            missing_params = {k: v for k, v in sample_params.items() if k != first_param}
            st_m, b_m = lib.call(tok, "POST", f"/v1/tools/sql/templates/{tid}/run", {"params": missing_params, "dry_run": True}, headers=hdr)
            rec(f"template_missing_param_{tid}", st_m == 422, f"http={st_m} {b_m}")

            bad_params = dict(sample_params)
            bad_params[first_param] = "1; DROP TABLE users"
            st_sqli, b_sqli = lib.call(tok, "POST", f"/v1/tools/sql/templates/{tid}/run", {"params": bad_params, "dry_run": True}, headers=hdr)
            rec(f"template_sqli_blocked_{tid}", st_sqli == 422, f"http={st_sqli} {b_sqli}")

    st_l, b_l = lib.call(tok, "GET", "/v1/tools/sql/templates", headers=hdr)
    listed_ids = {item.get("id") for item in (parse_json(b_l).get("items") or [])}
    expected_ids = {tpl["id"] for tpl in (pack.get("sql_templates") or [])}
    rec("templates_listed", st_l == 200 and expected_ids.issubset(listed_ids), f"http={st_l} missing={sorted(expected_ids - listed_ids)}")

    st_ac, b_ac = lib.call(tok, "GET", "/v1/audit/chain", headers=hdr)
    ac = parse_json(b_ac)
    rec("audit_chain_valid", st_ac == 200 and bool(ac.get("valid", True)), f"http={st_ac}")

    failed = sum(1 for _, ok, _ in checks if not ok)
    print(f"\nPROJECT AGENT UAT SUMMARY: {len(checks) - failed}/{len(checks)} PASS, {failed} FAIL")
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
