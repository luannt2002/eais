#!/usr/bin/env bash
set -uo pipefail

if [[ -f /tmp/eais-session-budget-pause ]]; then
  echo '{}'
  exit 0
fi

command -v python3 >/dev/null 2>&1 || { echo '{}'; exit 0; }

MODE="remind"
for arg in "$@"; do
  case "$arg" in
    --mode=remind) MODE="remind" ;;
    --mode=stop) MODE="stop" ;;
  esac
done

INPUT="$(cat 2>/dev/null || true)"

timeout 10 python3 -I - "$MODE" "$INPUT" <<'PY' 2>/dev/null || echo '{}'
import datetime
import glob
import json
import os
import subprocess
import sys
import time

mode = sys.argv[1] if len(sys.argv) > 1 else "remind"
raw_in = sys.argv[2] if len(sys.argv) > 2 else ""

try:
    payload = json.loads(raw_in) if raw_in.strip() else {}
except ValueError:
    payload = {}

if mode == "stop":
    if payload.get("continuationActive"):
        print("{}")
        sys.exit(0)
    term = payload.get("terminationReason", "")
    if term in ("USER_CANCELED", "ERROR"):
        print("{}")
        sys.exit(0)

repo = payload.get("cwd") or (payload.get("workspacePaths") or [""])[0] or os.getcwd()
tp = payload.get("transcriptPath", "")
conv_id = payload.get("conversationId") or os.path.basename(os.path.dirname(os.path.dirname(tp))) or "unknown"

soft = int(os.environ.get("EAIS_BUDGET_SOFT", 500000))
hard = int(os.environ.get("EAIS_BUDGET_HARD", 750000))
step = max(1, int(os.environ.get("EAIS_BUDGET_STEP", 100000)))
hand_h = float(os.environ.get("EAIS_BUDGET_HANDOFF_H", 3))
wip_h = float(os.environ.get("EAIS_BUDGET_WIP_H", 6))
age_min = int(os.environ.get("EAIS_BUDGET_AGE_DAYS", 1))
state_dir = os.environ.get("EAIS_BUDGET_STATE_DIR", "/tmp/eais-session-budget-state")

ctx = 0
age_days = 0
now = time.time()

if tp and os.path.isfile(tp):
    with open(tp, "rb") as fh:
        first_chunk = fh.read(4096)
        for line in first_chunk.splitlines():
            try:
                d0 = json.loads(line)
                ts = d0.get("created_at") or ""
                if ts:
                    t0 = datetime.datetime.strptime(ts[:19], "%Y-%m-%dT%H:%M:%S").replace(tzinfo=datetime.timezone.utc)
                    age_days = int((datetime.datetime.now(datetime.timezone.utc) - t0).total_seconds() // 86400)
                    break
            except (ValueError, TypeError):
                continue

        size = fh.seek(0, 2)
        fh.seek(max(0, size - 4 * 1024 * 1024))
        for raw in fh.read().splitlines():
            try:
                d = json.loads(raw)
            except ValueError:
                continue
            if d.get("type") != "PLANNER_RESPONSE":
                continue
            n = int(d.get("input_tokens", 0) or 0) + int(d.get("cache_read_tokens", 0) or 0)
            if n > 0:
                ctx = n

handoff_files = glob.glob(os.path.join(repo, "docs/handoff/START-SESSION-*.md")) if os.path.isdir(repo) else []
fresh_handoff = any((now - os.path.getmtime(p)) < hand_h * 3600 for p in handoff_files)

if mode == "stop":
    if ctx > hard and not fresh_handoff:
        reason = (
            f"SESSION CONTEXT HARD LIMIT: {ctx:,} tokens (limit {hard:,}) with no fresh handoff in the last {hand_h:g}h. "
            "Write docs/handoff/START-SESSION-<n>-<SCOPE>.md (current state, uncommitted files, next step + verify command) "
            "and advise the user to start a fresh session (pause hook: touch /tmp/eais-session-budget-pause)."
        )
        print(json.dumps({"decision": "continue", "reason": reason}, ensure_ascii=False))
    else:
        print("{}")
    sys.exit(0)

msgs = []

if ctx > soft:
    band = (ctx - soft) // step
    band_file = os.path.join(state_dir, f"{conv_id}.band")
    last_band = -1
    try:
        with open(band_file) as fh:
            last_band = int(fh.read().strip() or -1)
    except (OSError, ValueError):
        pass
    if band > last_band:
        try:
            os.makedirs(state_dir, exist_ok=True)
            with open(band_file, "w") as fh:
                fh.write(str(band))
        except OSError:
            pass
        msgs.append(
            f"SESSION CONTEXT BUDGET: {ctx:,} tokens (crossed {soft + band * step:,}). "
            "Tell the user concisely: (a) same task in progress -> run /compact after committing the current slice; "
            "(b) switching scope or seeing drift -> write docs/handoff/START-SESSION-<n>-<SCOPE>.md and open a new session."
        )

if age_days >= age_min:
    age_file = os.path.join(state_dir, f"{conv_id}.age")
    last_age = -1
    try:
        with open(age_file) as fh:
            last_age = int(fh.read().strip() or -1)
    except (OSError, ValueError):
        pass
    if age_days > last_age:
        try:
            os.makedirs(state_dir, exist_ok=True)
            with open(age_file, "w") as fh:
                fh.write(str(age_days))
        except OSError:
            pass
        msgs.append(
            f"LONG SESSION AGE: {age_days} day(s) old. Recommend finishing the current slice, committing, and starting a clean session."
        )

code_roots = [
    d for d in ("core", "data", "intelligence", "reliability", "execution", "platform", "observability", "cmd", "internal", "ui")
    if os.path.exists(os.path.join(repo, d))
]
if code_roots:
    try:
        st = subprocess.run(
            ["git", "status", "--porcelain", "--", *code_roots],
            cwd=repo,
            capture_output=True,
            text=True,
            timeout=3,
        ).stdout
        stale = []
        for line in st.splitlines():
            p = line[3:].strip()
            full = os.path.join(repo, p)
            if os.path.isfile(full) and (now - os.path.getmtime(full)) > wip_h * 3600:
                stale.append(p)
        if stale:
            wip_file = os.path.join(state_dir, f"{conv_id}.wip")
            last_wip = 0
            try:
                with open(wip_file) as fh:
                    last_wip = float(fh.read().strip() or 0)
            except (OSError, ValueError):
                pass
            if (now - last_wip) > 3600:
                try:
                    os.makedirs(state_dir, exist_ok=True)
                    with open(wip_file, "w") as fh:
                        fh.write(str(now))
                except OSError:
                    pass
                msgs.append(
                    f"STALE WIP: {len(stale)} uncommitted code file(s) older than {wip_h:g}h (e.g. {stale[0]}). Ask the user whether to commit before starting a new slice."
                )
    except (OSError, subprocess.SubprocessError):
        pass

if not msgs:
    print("{}")
    sys.exit(0)

print(json.dumps({
    "injectSteps": [
        {
            "systemMessage": {
                "systemMessage": "\n".join(msgs),
            }
        }
    ]
}, ensure_ascii=False))
PY
exit 0
