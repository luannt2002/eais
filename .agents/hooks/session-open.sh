#!/usr/bin/env bash
set -uo pipefail

if [[ -f /tmp/eais-session-open-pause ]]; then
  echo '{}'
  exit 0
fi

command -v python3 >/dev/null 2>&1 || { echo '{}'; exit 0; }

INPUT="$(cat 2>/dev/null || true)"

timeout 8 python3 -I - "$INPUT" <<'PY' 2>/dev/null || echo '{}'
import glob
import json
import os
import subprocess
import sys
import time

raw_in = sys.argv[1] if len(sys.argv) > 1 else ""
try:
    payload = json.loads(raw_in) if raw_in.strip() else {}
except ValueError:
    payload = {}

repo = payload.get("cwd") or (payload.get("workspacePaths") or [""])[0] or os.getcwd()
if not repo or not os.path.isdir(repo):
    print("{}")
    sys.exit(0)

untracked_lim = int(os.environ.get("EAIS_OPEN_UNTRACKED", 25))
dirty_lim = int(os.environ.get("EAIS_OPEN_DIRTY", 10))
roots = [
    "core", "data", "intelligence", "reliability", "execution",
    "platform", "observability", "cmd", "internal", "evals", "ui", "docs",
]

def git(*args):
    try:
        r = subprocess.run(
            ["git", *args],
            cwd=repo,
            capture_output=True,
            text=True,
            timeout=4,
        )
        return r.stdout if r.returncode == 0 else ""
    except (OSError, subprocess.SubprocessError):
        return ""

lines = []
existing_roots = [d for d in roots if os.path.exists(os.path.join(repo, d))]
st = git("status", "--porcelain", "-uall", "--", *existing_roots) if existing_roots else ""

untracked = [l[3:].strip() for l in st.splitlines() if l.startswith("??")]
modified = [l[3:].strip() for l in st.splitlines() if l and not l.startswith("??")]

if len(untracked) >= untracked_lim:
    now = time.time()
    old = sum(1 for p in untracked if os.path.isfile(os.path.join(repo, p)) and now - os.path.getmtime(os.path.join(repo, p)) > 86400)
    top = {}
    for p in untracked:
        d = "/".join(p.split("/")[:-1][:2]) or "(root)"
        top[d] = top.get(d, 0) + 1
    big = ", ".join(f"{d}/ ({n})" for d, n in sorted(top.items(), key=lambda x: -x[1])[:3])
    lines.append(f"- Untracked: {len(untracked)} files ({old} > 24h), top: {big}.")

if len(modified) >= dirty_lim:
    lines.append(f"- Dirty WIP: {len(modified)} modified files in workspace (check if another session is active before editing overlapping packages).")

ab = git("rev-list", "--left-right", "--count", "HEAD...@{u}").split()
git_dir = git("rev-parse", "--git-dir").strip() or ".git"
fh = os.path.join(repo, git_dir, "FETCH_HEAD") if not os.path.isabs(git_dir) else os.path.join(git_dir, "FETCH_HEAD")
age_h = int((time.time() - os.path.getmtime(fh)) / 3600) if os.path.exists(fh) else None
age_note = f" (last fetch {age_h}h ago)" if age_h is not None else ""

if len(ab) == 2 and ab != ["0", "0"]:
    lines.append(f"- Git sync: HEAD ahead {ab[0]}, behind {ab[1]} vs upstream{age_note}.")
elif age_h is not None and age_h > 24:
    lines.append(f"- Git sync: last fetch was {age_h}h ago; run 'git fetch' before assuming synced.")

handoffs = sorted(
    glob.glob(os.path.join(repo, "docs/handoff/START-SESSION-*.md")),
    key=os.path.getmtime,
    reverse=True,
)
if handoffs:
    rel = os.path.relpath(handoffs[0], repo)
    lines.append(f"- Latest handoff: {rel} (read if continuing that scope).")

if not lines:
    print("{}")
    sys.exit(0)

msg = "EAIS SESSION START STATE:\n" + "\n".join(lines)
print(json.dumps({
    "injectSteps": [
        {
            "systemMessage": {
                "systemMessage": msg,
            }
        }
    ]
}, ensure_ascii=False))
PY
exit 0
