#!/usr/bin/env python3
"""Config-driven UAT seed: SSO accounts + tenant + capabilities + bot documents.

Usage: seed.py [--config bot.json] [--tenant SLUG] [--doc-url URL] [--restart-sso]
"""
import argparse, json, os, secrets, subprocess, sys, time
sys.path.insert(0, os.path.dirname(__file__))
import lib


def write_users(env, tenant):
    os.makedirs(lib.STATE, mode=0o700, exist_ok=True)
    path = os.path.join(lib.STATE, "creds.json")
    pw = json.load(open(path)) if os.path.exists(path) else {}
    for name in list(lib.ACCOUNTS) + ["bootstrap"]:
        pw.setdefault(name, "Uat@" + secrets.token_hex(8))
    users = [{"username": env["SSO_SEED_ADMIN_USER"], "password": env["SSO_SEED_ADMIN_PASSWORD"],
              "sub": env["SSO_SEED_ADMIN_SUB"], "tenant_id": env["SSO_SEED_ADMIN_TENANT"], "display_name": "EAIS Admin"}]
    for name, a in lib.ACCOUNTS.items():
        users.append({"username": "%s@%s" % (name, lib.DOMAIN), "password": pw[name], "sub": a["sub"],
                      "tenant_id": tenant, "display_name": "UAT " + name})
    users.append({"username": "bootstrap@" + lib.DOMAIN, "password": pw["bootstrap"],
                  "sub": env["SSO_SEED_ADMIN_SUB"], "tenant_id": tenant, "display_name": "UAT bootstrap"})
    for fname, data in (("creds.json", pw), ("users.json", users)):
        p = os.path.join(lib.STATE, fname)
        json.dump(data, open(p, "w"))
        os.chmod(p, 0o600)
    return os.path.join(lib.STATE, "users.json")


def restart_sso(env, users_file):
    subprocess.run(["pkill", "-f", "sso-portal"], check=False)
    time.sleep(1)
    binary = os.path.join(lib.STATE, "sso-portal")
    subprocess.run(["go", "build", "-o", binary, "./tools/sso-portal"], cwd=lib.ROOT, check=True)
    e = dict(os.environ, **env, SSO_USERS_FILE=users_file)
    log = open(os.path.join(lib.STATE, "sso.log"), "w")
    subprocess.Popen([binary], env=e, stdout=log, stderr=log, start_new_session=True)
    time.sleep(2)


def provision(env, cfg):
    tenant = cfg["tenant"]
    boot = lib.login("bootstrap@" + lib.DOMAIN, lib.creds()["bootstrap"])
    if lib.call(boot, "GET", "/v1/auth/me")[0] == 200:
        print("tenant %s exists" % tenant)
    else:
        admin = lib.login(env["SSO_SEED_ADMIN_USER"], env["SSO_SEED_ADMIN_PASSWORD"])
        st, b = lib.call(admin, "POST", "/v1/tenants", {
            "slug": tenant,
            "bot_mode": cfg.get("bot_mode", "docs_only"),
            "instructions": cfg.get("instructions", ""),
            "capabilities": cfg.get("capabilities")})
        print("tenant", tenant, st, "" if st == 201 else b[:120])
        boot = lib.login("bootstrap@" + lib.DOMAIN, lib.creds()["bootstrap"])
    for name, a in lib.ACCOUNTS.items():
        st, _ = lib.call(boot, "PUT", "/v1/members", {
            "sso_sub": a["sub"], "workspace_id": "ws-" + tenant,
            "roles": a["roles"], "entity_scope": "*", "status": "active"})
        print("member", name, st)


def ingest_docs(cfg):
    root = lib.token_for("root")
    for doc in cfg.get("documents", []):
        if doc.get("url"):
            st, b = lib.call(root, "POST", "/v1/ingest/sync-url", {"name": doc["name"], "url": doc["url"]})
            print("sync-url", doc["name"], st, "" if st in (200, 201) else b[:120])
        elif doc.get("file") and os.path.exists(doc["file"]):
            fields = {"valid_from": doc.get("valid_from", ""), "valid_to": doc.get("valid_to", "")}
            body, h = lib.multipart(fields, "file", os.path.basename(doc["file"]), open(doc["file"], "rb").read())
            st, b = lib.call(root, "POST", "/v1/ingest/upload", raw=body, headers=h)
            print("upload", doc["file"], st, "" if st in (200, 201) else b[:120])


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("--config")
    ap.add_argument("--tenant")
    ap.add_argument("--doc-url")
    ap.add_argument("--restart-sso", action="store_true")
    a = ap.parse_args()
    env = lib.load_env()
    cfg = lib.load_bot_config(a.config, a.tenant, a.doc_url)
    users_file = write_users(env, cfg["tenant"])
    if a.restart_sso:
        restart_sso(env, users_file)
    provision(env, cfg)
    ingest_docs(cfg)
