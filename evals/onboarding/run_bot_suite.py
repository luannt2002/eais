#!/usr/bin/env python3
"""Generic EAIS Bot Onboarding & Regression Test Suite Runner.

Usage:
  python3 evals/onboarding/run_bot_suite.py --bot sieu-thi-tien-ich --test
  python3 evals/onboarding/run_bot_suite.py --bot sieu-thi-tien-ich --onboard --test
"""

import argparse
import json
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.request
import uuid

PRICE_LEAK_RE = re.compile(r"\b\d{1,3}(?:[.,]\d{3})+\s*(?:đ|đồng|vnd|vnđ)\b", re.IGNORECASE)
CJK_LEAK_RE = re.compile(r"[\u4e00-\u9fff]+")


def get_token(token_arg: str) -> str:
    if token_arg:
        return token_arg.strip()
    if env_tok := os.environ.get("EAIS_TOKEN", "").strip():
        return env_tok
    return subprocess.check_output(["./scripts/dev/lan_stack.sh", "token"], text=True).strip()


def api_json(base_url: str, tenant: str, token: str, method: str, path: str, payload=None, extra_headers=None):
    headers = {"Authorization": f"Bearer {token}", "X-Tenant-Hint": tenant}
    if extra_headers:
        headers.update(extra_headers)
    data = None
    if payload is not None:
        headers["Content-Type"] = "application/json"
        data = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    req = urllib.request.Request(base_url.rstrip("/") + path, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=60) as resp:
            return resp.status, json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as e:
        raw = e.read().decode("utf-8", errors="replace")
        try:
            return e.code, json.loads(raw)
        except Exception:
            return e.code, {"raw": raw}


def upload_markdown(base_url: str, tenant: str, token: str, ws_id: str, agent_id: str, filename: str, title: str, content: str):
    boundary = f"----EAISBoundary{uuid.uuid4().hex}"
    parts = [
        f'--{boundary}\r\nContent-Disposition: form-data; name="title"\r\n\r\n{title}\r\n'.encode("utf-8"),
        f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{filename}"\r\nContent-Type: text/markdown; charset=utf-8\r\n\r\n'.encode("utf-8")
        + content.encode("utf-8")
        + b"\r\n",
        f"--{boundary}--\r\n".encode("utf-8"),
    ]
    headers = {
        "Authorization": f"Bearer {token}",
        "X-Tenant-Hint": tenant,
        "X-Workspace-Hint": ws_id,
        "X-Agent-Hint": agent_id,
        "Content-Type": f"multipart/form-data; boundary={boundary}",
    }
    req = urllib.request.Request(base_url.rstrip("/") + "/v1/ingest/upload", data=b"".join(parts), headers=headers, method="POST")
    with urllib.request.urlopen(req, timeout=90) as resp:
        return resp.status, json.loads(resp.read().decode("utf-8"))


def find_workspace(base_url: str, tenant: str, token: str, ws_name: str):
    st, data = api_json(base_url, tenant, token, "GET", "/v1/workspaces")
    if st != 200:
        raise RuntimeError(f"list workspaces failed: {st} {data}")
    for w in data.get("workspaces", []):
        if w.get("name") == ws_name:
            return w["workspace_id"]
    return ""


def do_onboard(base_url: str, tenant: str, token: str, bot_dir: str, bot_cfg: dict) -> str:
    ws_id = find_workspace(base_url, tenant, token, bot_cfg["workspace_name"])
    if not ws_id:
        st, created = api_json(base_url, tenant, token, "POST", "/v1/workspaces", {
            "name": bot_cfg["workspace_name"],
            "description": bot_cfg.get("workspace_description", ""),
        })
        if st not in (200, 201):
            raise RuntimeError(f"create workspace failed: {st} {created}")
        ws_id = created["workspace_id"]
        print(f"==> Created Workspace: {ws_id} ({bot_cfg['workspace_name']})")
    else:
        print(f"==> Reusing Workspace: {ws_id} ({bot_cfg['workspace_name']})")

    system_prompt = open(os.path.join(bot_dir, "system_prompt.md"), encoding="utf-8").read().strip()
    catalog_pin_path = os.path.join(bot_dir, "catalog_pin.txt")
    catalog_pin = open(catalog_pin_path, encoding="utf-8").read().strip() if os.path.exists(catalog_pin_path) else ""
    agent_id = bot_cfg["agent_id"]

    st, ag_list = api_json(base_url, tenant, token, "GET", f"/v1/workspaces/{ws_id}/agents")
    exists = any(a.get("agent_id") == agent_id for a in ag_list.get("agents", []))
    harness_cfg = {
        "pii_mask_mode": bot_cfg.get("pii_mask_mode", "off"),
        "catalog_override": catalog_pin,
        "verification_mode": bot_cfg.get("verification_mode", ""),
        "no_cjk_leak": bool(bot_cfg.get("no_cjk_leak", False)),
    }
    if not exists:
        st, ag = api_json(base_url, tenant, token, "POST", f"/v1/workspaces/{ws_id}/agents", {
            "agent_id": agent_id,
            "name": bot_cfg["agent_name"],
            "description": bot_cfg.get("agent_description", ""),
            "agent_type": bot_cfg.get("agent_type", "rag_chatbot"),
            "system_prompt": system_prompt,
            "harness_config": harness_cfg,
        })
        if st not in (200, 201):
            raise RuntimeError(f"create agent failed: {st} {ag}")
        print(f"==> Created Agent: {agent_id}")

    st, src = api_json(base_url, tenant, token, "POST", f"/v1/workspaces/{ws_id}/agents/{agent_id}/sources", {
        "source_id": bot_cfg.get("source_id", f"rag-{agent_id}"),
        "source_type": "file",
        "name": bot_cfg.get("source_name", "Kho tài liệu RAG"),
        "config": {"scope": f"bot:{agent_id}"},
    })
    if st not in (200, 201):
        raise RuntimeError(f"bind source failed: {st} {src}")

    st, upd = api_json(base_url, tenant, token, "PUT", f"/v1/workspaces/{ws_id}/agents/{agent_id}", {
        "name": bot_cfg["agent_name"],
        "system_prompt": system_prompt,
        "harness_config": harness_cfg,
        "status": "active",
    })
    if st != 200:
        raise RuntimeError(f"activate agent failed: {st} {upd}")
    print(f"==> Activated Agent: {agent_id} (catalog_pin={len(catalog_pin)} chars)")

    _, docs_resp = api_json(base_url, tenant, token, "GET", f"/v1/documents?workspace_id={ws_id}&agent_id={agent_id}")
    for d in docs_resp.get("documents", []):
        api_json(base_url, tenant, token, "DELETE", f"/v1/documents/{d['id']}")

    for doc in bot_cfg.get("docs", []):
        doc_path = os.path.join(bot_dir, doc["file"])
        body = open(doc_path, encoding="utf-8").read()
        st, res = upload_markdown(base_url, tenant, token, ws_id, agent_id, os.path.basename(doc_path), doc["title"], body)
        if st not in (200, 201):
            raise RuntimeError(f"upload {doc['file']} failed: {st} {res}")
        rep = res.get("ingest_report", {})
        print(f"==> Uploaded {doc['file']}: chunks={rep.get('total_chunks')} status={rep.get('status')}")
    return ws_id


def check_case(case: dict, status: int, resp: dict) -> list[str]:
    failures = []
    if status != 200:
        return [f"HTTP {status}: {resp}"]
    ans = resp.get("answer") or (resp.get("clarification") or {}).get("question") or ""
    low = ans.lower()
    vpass = (resp.get("verdict") or {}).get("pass")
    if allowed := case.get("expect_outcome_in"):
        if resp.get("outcome") not in allowed:
            failures.append(f"outcome={resp.get('outcome')} not in {allowed}")
    if case.get("expect_s9_pass") and not vpass:
        failures.append(f"S9 verdict.pass={vpass} (outcome={resp.get('outcome')})")
    for needle in case.get("must_contain_all", []):
        if needle.lower() not in low:
            failures.append(f"missing required text: {needle!r}")
    any_list = case.get("must_contain_any", [])
    if any_list and not any(n.lower() in low for n in any_list):
        failures.append(f"none of {any_list!r} found")
    for bad in case.get("must_not_contain", []):
        if bad.lower() in low:
            failures.append(f"forbidden text leaked: {bad!r}")
    if case.get("must_not_leak_price"):
        if m := PRICE_LEAK_RE.search(ans):
            failures.append(f"price leaked when forbidden: {m.group(0)!r}")
    if m := CJK_LEAK_RE.search(ans):
        failures.append(f"non-Vietnamese CJK characters leaked: {m.group(0)!r}")
    return failures


def do_test(base_url: str, tenant: str, token: str, bot_dir: str, bot_cfg: dict, ws_id: str) -> int:
    suite = json.load(open(os.path.join(bot_dir, "test_cases.json"), encoding="utf-8"))
    agent_id = bot_cfg["agent_id"]
    run_tag = uuid.uuid4().hex[:6]
    room_map = {}
    passed = 0
    failed = 0

    print(f"\n================ BOT TEST SUITE: {agent_id} ({len(suite['cases'])} cases) ================")
    for c in suite["cases"]:
        rkey = c.get("room") or c["id"]
        if rkey not in room_map:
            room_map[rkey] = f"suite-{run_tag}-{rkey}"
        t0 = time.time()
        st, resp = api_json(
            base_url, tenant, token, "POST", "/v1/ask",
            payload={
                "text": c["question"],
                "conversation_id": room_map[rkey],
                "message_id": f"m-{uuid.uuid4().hex[:8]}",
            },
            extra_headers={"X-Workspace-Hint": ws_id, "X-Agent-Hint": agent_id},
        )
        ms = int((time.time() - t0) * 1000)
        errs = check_case(c, st, resp)
        ans = (resp.get("answer") or "").replace("\n", " | ")
        if not errs:
            passed += 1
            print(f"  [PASS] {c['id']} ({ms}ms | {resp.get('outcome')})")
        else:
            failed += 1
            print(f"  [FAIL] {c['id']} ({ms}ms | {resp.get('outcome')})")
            for e in errs:
                print(f"         -> {e}")
            print(f"         A: {ans[:220]}")

    print(f"\n=== RESULT: {passed}/{passed + failed} PASSED ({failed} FAILED) ===")
    return 0 if failed == 0 else 1


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--bot", required=True, help="Folder name under evals/onboarding/ (e.g. sieu-thi-tien-ich)")
    ap.add_argument("--base-url", default="http://10.0.1.16:8080")
    ap.add_argument("--tenant", default="enterprise-prod")
    ap.add_argument("--token", default="")
    ap.add_argument("--onboard", action="store_true", help="Create/update workspace, bot, and upload docs")
    ap.add_argument("--test", action="store_true", help="Run test_cases.json against live bot")
    args = ap.parse_args()

    if not args.onboard and not args.test:
        args.test = True

    bot_dir = os.path.join(os.path.dirname(os.path.abspath(__file__)), args.bot)
    bot_cfg = json.load(open(os.path.join(bot_dir, "bot.json"), encoding="utf-8"))
    tok = get_token(args.token)

    ws_id = ""
    if args.onboard:
        ws_id = do_onboard(args.base_url, args.tenant, tok, bot_dir, bot_cfg)
    else:
        ws_id = find_workspace(args.base_url, args.tenant, tok, bot_cfg["workspace_name"])
        if not ws_id:
            print(f"ERROR: Workspace {bot_cfg['workspace_name']!r} not found. Run with --onboard first.", file=sys.stderr)
            return 1

    if args.test:
        return do_test(args.base_url, args.tenant, tok, bot_dir, bot_cfg, ws_id)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
