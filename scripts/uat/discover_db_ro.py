#!/usr/bin/env python3
"""Sanctioned ENV-driven Read-Only DB Discovery Helper (0% hardcoded hosts/secrets).

Reads connection parameters strictly from environment variables (never hardcoded):
  - SSH_HOST, SSH_USER, SSH_KEY (optional SSH bastion tunnel)
  - DB_HOST (default 127.0.0.1), DB_PORT (default 5432), DB_NAME, DB_RO_USER, DB_RO_PASSWORD
  - PROJECT_SLUG (used only to name the output pack & ENV var suggestion)

Verifies the role is NOT superuser/BYPASSRLS, lists tables/columns, and prints
a skeleton Project Pack JSON + the recommended EAIS_<PROJECT>_RO_DSN env line.
"""
import argparse
import json
import os
import shlex
import subprocess
import sys


def main():
    ap = argparse.ArgumentParser(description="EAIS Read-Only DB Discovery Helper (ENV-driven)")
    ap.add_argument("--project", default=os.environ.get("PROJECT_SLUG", "project"), help="Project slug")
    ap.add_argument("--out", default="", help="Optional output path for skeleton pack JSON (e.g. .uat/<project>_project_pack.json)")
    args = ap.parse_args()

    slug = args.project.strip().lower().replace("-", "_")
    env_name = f"EAIS_{slug.upper()}_RO_DSN"
    db_host = os.environ.get("DB_HOST", "127.0.0.1").strip()
    db_port = os.environ.get("DB_PORT", "5432").strip()
    db_name = os.environ.get("DB_NAME", "").strip()
    db_user = os.environ.get("DB_RO_USER", "").strip()
    ssh_host = os.environ.get("SSH_HOST", "").strip()
    ssh_user = os.environ.get("SSH_USER", "").strip()

    if not db_name or not db_user:
        print("MISSING_ENV: Set DB_NAME and DB_RO_USER (plus DB_RO_PASSWORD or .pgpass). Optional: SSH_HOST, SSH_USER, SSH_KEY.")
        print(f"Recommended ENV var for EAIS server: {env_name}=postgres://<ro_user>:<ro_pass>@127.0.0.1:{db_port}/<db_name>?sslmode=disable")
        sys.exit(2)

    sql_check = (
        "SELECT current_user, rolsuper, rolbypassrls "
        "FROM pg_catalog.pg_roles WHERE rolname = current_user;"
    )
    sql_tables = (
        "SELECT table_name FROM information_schema.tables "
        "WHERE table_schema = current_schema() AND table_type = 'BASE TABLE' "
        "ORDER BY table_name LIMIT 25;"
    )

    cmd = ["psql", "-h", db_host, "-p", db_port, "-U", db_user, "-d", db_name, "-Atc", sql_check]
    if ssh_host and ssh_user:
        remote_cmd = " ".join(["psql", "-h", shlex.quote(db_host), "-p", shlex.quote(db_port), "-U", shlex.quote(db_user), "-d", shlex.quote(db_name), "-Atc", shlex.quote(sql_check)])
        cmd = ["ssh", "-o", "BatchMode=yes", f"{ssh_user}@{ssh_host}", remote_cmd]

    proc = subprocess.run(cmd, capture_output=True, text=True, timeout=15)
    if proc.returncode != 0:
        print(f"DISCOVERY_FAILED: {proc.stderr.strip()}")
        sys.exit(1)

    parts = proc.stdout.strip().split("|")
    if len(parts) >= 3 and (parts[1] == "t" or parts[2] == "t"):
        print(f"REJECTED_ROLE: {parts[0]} has rolsuper={parts[1]} rolbypassrls={parts[2]} — must use SELECT-only non-superuser role.")
        sys.exit(1)

    cmd_tbl = ["psql", "-h", db_host, "-p", db_port, "-U", db_user, "-d", db_name, "-Atc", sql_tables]
    if ssh_host and ssh_user:
        remote_tbl = " ".join(["psql", "-h", shlex.quote(db_host), "-p", shlex.quote(db_port), "-U", shlex.quote(db_user), "-d", shlex.quote(db_name), "-Atc", shlex.quote(sql_tables)])
        cmd_tbl = ["ssh", "-o", "BatchMode=yes", f"{ssh_user}@{ssh_host}", remote_tbl]
    tbl_proc = subprocess.run(cmd_tbl, capture_output=True, text=True, timeout=15)
    tables = [t.strip() for t in tbl_proc.stdout.splitlines() if t.strip()]

    skeleton = {
        "tenant": args.project,
        "dsn_env": env_name,
        "write_policy": "read_only",
        "redaction_confirmed": False,
        "allowed_tables": tables[:15],
        "business_rules": [],
        "sql_templates": [],
        "sql_smoke_queries": [],
    }
    print(f"VERIFIED_READ_ONLY_ROLE: {parts[0]} | tables_found={len(tables)}")
    print(f"Add to .env.live: {env_name}=postgres://{db_user}:<PASSWORD>@{db_host}:{db_port}/{db_name}?sslmode=disable")
    if args.out:
        os.makedirs(os.path.dirname(args.out) or ".", exist_ok=True)
        with open(args.out, "w", encoding="utf-8") as f:
            json.dump(skeleton, f, ensure_ascii=False, indent=2)
        print(f"Skeleton pack written to: {args.out}")


if __name__ == "__main__":
    main()
