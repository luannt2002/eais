#!/usr/bin/env python3
"""Offline Harness2 8-Component Validator, Lesson Library & Propose-Probe-Compose Gate for EAIS.

Implements the deterministic invariants of recursive agent harnessing (google-research/harness2)
without mutating production code or bypassing enterprise governance:
  1. 8-Component Taxonomy with Soft vs Locked approval boundary, INV vs DOM dimension,
     and Context-Cost hierarchy:
       - soft   (auto-proposable, human-reviewed): system_prompt, memory,
         tool_guidance, subagents, skills
       - locked (human-only, 4-eyes required): guardrails, scripts, plugins
  2. Deterministic Surface Audit (modeled on harness2/core/tree.py):
       - Always-on char budget cap (.agents/rules/*.md <= always_on_max_chars)
       - Skill frontmatter (`name` == dir slug, non-empty `description`) + verbatim trigger line
       - Hooks schema & script existence (.agents/hooks.json)
       - Python script compile check (scripts/ci, scripts/uat, .agents/skills/*/scripts)
       - Memory ledger causal hygiene (blocks confounded `keep` lessons)
  3. Persistent Cross-Task Causal Experience Ledger (JSONL + generated INDEX.md) storing
     verified Propose -> Probe -> Compose behavioral contrasts and KEEP_BASE decisions.

Zero external dependencies. Never writes to production code or core policies.
"""
import argparse
import collections
import datetime
import glob
import json
import os
import re
import shlex
import sys

DEFAULT_LIBRARY_PATH = os.path.join(
    ".agents", "skills", "eais-llm-qa-agent", "memory", "qa_memory.jsonl"
)
DEFAULT_MANIFEST_PATH = os.path.join(".agents", "harness_manifest.json")

COMPONENT_SPECS = {
    "system_prompt": {"tier": "soft", "dimension": "DOM", "context_cost": "always_on"},
    "guardrails": {"tier": "locked", "dimension": "INV", "context_cost": "always_on"},
    "memory": {"tier": "soft", "dimension": "DOM", "context_cost": "on_demand"},
    "tool_guidance": {"tier": "soft", "dimension": "INV", "context_cost": "always_on"},
    "subagents": {"tier": "soft", "dimension": "INV", "context_cost": "isolated_context"},
    "skills": {"tier": "soft", "dimension": "DOM", "context_cost": "on_demand"},
    "scripts": {"tier": "locked", "dimension": "INV", "context_cost": "on_demand"},
    "plugins": {"tier": "locked", "dimension": "INV", "context_cost": "tool_loop"},
}

SOFT_COMPONENTS = frozenset(k for k, v in COMPONENT_SPECS.items() if v["tier"] == "soft")
LOCKED_COMPONENTS = frozenset(k for k, v in COMPONENT_SPECS.items() if v["tier"] == "locked")
ALL_COMPONENTS = frozenset(COMPONENT_SPECS.keys())

VALID_SCOPES = frozenset({"universal", "project_pack"})
VALID_DECISIONS = frozenset({"keep", "reject", "inconclusive", "keep_base", "no_entry"})
VALID_VERDICTS = frozenset({"helped", "hurt", "no_observed_effect", "confounded"})
VALID_CONFIDENCES = frozenset({"high", "medium", "low"})
VALID_DIMENSIONS = frozenset({"INV", "DOM"})


def component_tier(component):
    spec = COMPONENT_SPECS.get(component)
    if spec is None:
        raise ValueError(
            f"unknown component '{component}'; expected one of: {', '.join(sorted(ALL_COMPONENTS))}"
        )
    return spec["tier"]


def governance_meta(component):
    tier = component_tier(component)
    spec = COMPONENT_SPECS[component]
    return {
        "component": component,
        "tier": tier,
        "dimension": spec["dimension"],
        "context_cost": spec["context_cost"],
        "auto_propose_allowed": tier == "soft",
        "requires_human_approval": True,
        "requires_four_eyes": tier == "locked",
    }


def load_lessons(path):
    if not os.path.exists(path):
        return []
    lessons = []
    with open(path, encoding="utf-8") as fh:
        for line_no, raw in enumerate(fh, start=1):
            text = raw.strip()
            if not text:
                continue
            try:
                lessons.append(json.loads(text))
            except json.JSONDecodeError as exc:
                raise ValueError(f"invalid JSON in {path} at line {line_no}: {exc}") from exc
    return lessons


def append_lesson(path, entry):
    parent = os.path.dirname(path)
    if parent:
        os.makedirs(parent, exist_ok=True)
    with open(path, "a", encoding="utf-8") as fh:
        fh.write(json.dumps(entry, ensure_ascii=False) + "\n")


def load_metric_report(path):
    with open(path, encoding="utf-8") as fh:
        data = json.load(fh)
    if not isinstance(data, dict):
        raise ValueError(f"report {path} must be a JSON object")
    return data


def resolve_metric(report, metric_path):
    current = report
    for part in metric_path.split("."):
        if not isinstance(current, dict) or part not in current:
            raise ValueError(f"metric path '{metric_path}' not found in report")
        current = current[part]
    if isinstance(current, bool) or not isinstance(current, (int, float)):
        raise ValueError(
            f"metric path '{metric_path}' must be numeric, got {type(current).__name__}"
        )
    return float(current)


def compute_compose_decision(baseline, candidate, component, metric, direction, min_delta, change):
    gov = governance_meta(component)
    b_val = resolve_metric(baseline, metric)
    c_val = resolve_metric(candidate, metric)
    raw_delta = round(c_val - b_val, 6)
    improvement = raw_delta if direction == "higher" else round(-raw_delta, 6)

    if improvement >= min_delta:
        decision = "keep"
        verdict = "helped"
        reason = f"{metric} improved by {improvement:+.6g} (threshold >= {min_delta})"
    elif improvement <= -min_delta:
        decision = "reject"
        verdict = "hurt"
        reason = f"{metric} regressed by {improvement:+.6g} (threshold <= -{min_delta})"
    else:
        decision = "inconclusive"
        verdict = "no_observed_effect"
        reason = f"{metric} delta {improvement:+.6g} is within noise band (+/-{min_delta}); KEEP_BASE applies"

    if gov["tier"] == "locked" and decision == "keep":
        reason += "; locked component requires 4-eyes human approval before any edit"

    return {
        "schema_version": 2,
        "timestamp": datetime.datetime.now(datetime.timezone.utc).isoformat(),
        "metric": metric,
        "direction": direction,
        "baseline_value": b_val,
        "candidate_value": c_val,
        "delta": raw_delta,
        "improvement": improvement,
        "min_delta": min_delta,
        "decision": decision,
        "verdict": verdict,
        "change": change,
        "governance": gov,
        "reason": reason,
    }


def validate_lesson_entry(entry):
    verdict = entry.get("verdict")
    decision = entry.get("decision")
    if verdict == "confounded" and decision == "keep":
        raise ValueError(
            "confounded evidence cannot be recorded as 'keep'; use 'inconclusive' or 'no_entry' to prevent library poisoning"
        )


def cmd_record(args):
    gov = governance_meta(args.component)
    delta = None
    if args.baseline is not None and args.candidate is not None:
        delta = round(args.candidate - args.baseline, 6)
    dimension = args.dimension or gov["dimension"]
    verdict = args.verdict or (
        "helped" if args.decision == "keep"
        else "hurt" if args.decision == "reject"
        else "no_observed_effect"
    )
    entry = {
        "schema_version": 2,
        "timestamp": datetime.datetime.now(datetime.timezone.utc).isoformat(),
        "component": args.component,
        "dimension": dimension,
        "tier": gov["tier"],
        "scope": args.scope,
        "decision": args.decision,
        "verdict": verdict,
        "confidence": args.confidence,
        "cue": (args.cue or "").strip(),
        "lesson": (args.lesson or "").strip(),
        "signal": args.signal.strip(),
        "change": args.change.strip(),
        "metric": args.metric or "",
        "baseline": args.baseline,
        "candidate": args.candidate,
        "delta": delta,
        "evidence": args.evidence or "",
        "requires_four_eyes": gov["requires_four_eyes"],
    }
    if not entry["signal"] or not entry["change"]:
        raise ValueError("--signal and --change must be non-empty")
    validate_lesson_entry(entry)
    if args.dry_run:
        print(json.dumps({"dry_run": True, "entry": entry}, ensure_ascii=False, indent=2))
        return 0
    append_lesson(args.library, entry)
    print(json.dumps({"recorded": True, "library": args.library, "entry": entry}, ensure_ascii=False, indent=2))
    return 0


def cmd_propose_compose(args):
    baseline = load_metric_report(args.baseline)
    candidate = load_metric_report(args.candidate)
    proposal = compute_compose_decision(
        baseline=baseline,
        candidate=candidate,
        component=args.component,
        metric=args.metric,
        direction=args.direction,
        min_delta=args.min_delta,
        change=args.change.strip(),
    )
    if args.record and not args.dry_run:
        append_lesson(args.library, {
            "schema_version": 2,
            "timestamp": proposal["timestamp"],
            "component": args.component,
            "dimension": proposal["governance"]["dimension"],
            "tier": proposal["governance"]["tier"],
            "scope": args.scope,
            "decision": proposal["decision"],
            "verdict": proposal["verdict"],
            "confidence": "medium",
            "cue": (args.cue or "").strip(),
            "lesson": (args.lesson or proposal["change"]).strip(),
            "signal": args.signal.strip() or f"{args.metric} probe comparison",
            "change": proposal["change"],
            "metric": args.metric,
            "baseline": proposal["baseline_value"],
            "candidate": proposal["candidate_value"],
            "delta": proposal["delta"],
            "evidence": f"{args.baseline} vs {args.candidate}",
            "requires_four_eyes": proposal["governance"]["requires_four_eyes"],
        })
        proposal["recorded_to"] = args.library
    print(json.dumps(proposal, ensure_ascii=False, indent=2))
    return 0


def cmd_list(args):
    lessons = load_lessons(args.library)
    filtered = [
        item for item in lessons
        if (not args.component or item.get("component") == args.component)
        and (not args.scope or item.get("scope") == args.scope)
        and (not args.decision or item.get("decision") == args.decision)
        and (not args.verdict or item.get("verdict") == args.verdict)
    ]
    print(json.dumps({"count": len(filtered), "lessons": filtered}, ensure_ascii=False, indent=2))
    return 0


def rebuild_memory_index(library_path, index_path=None):
    lessons = load_lessons(library_path)
    out_path = index_path or os.path.join(os.path.dirname(library_path), "INDEX.md")
    lines = [
        "# EAIS Harness Experience Library Index",
        "",
        "Generated from `qa_memory.jsonl`. Browse by component and cue; re-verify facts before reusing across tasks.",
        "",
    ]
    if not lessons:
        lines.append("_(empty — no verified harness lessons recorded yet)_")
    else:
        for idx, item in enumerate(lessons, start=1):
            comp = item.get("component", "unknown")
            dim = item.get("dimension", COMPONENT_SPECS.get(comp, {}).get("dimension", ""))
            decision = item.get("decision", "")
            verdict = item.get("verdict", "")
            cue = item.get("cue") or item.get("signal", "")
            lesson = item.get("lesson") or item.get("change", "")
            evidence = item.get("evidence", "")
            lines.extend([
                f"## {idx}. `{comp}` ({dim}) — `{decision}` / `{verdict}`",
                f"- **cue:** {cue}",
                f"- **lesson:** {lesson}",
                f"- **evidence:** {evidence or 'n/a'}",
                "",
            ])
    parent = os.path.dirname(out_path)
    if parent:
        os.makedirs(parent, exist_ok=True)
    with open(out_path, "w", encoding="utf-8") as fh:
        fh.write("\n".join(lines).rstrip() + "\n")
    return out_path, len(lessons)


def cmd_rebuild_index(args):
    out_path, count = rebuild_memory_index(args.library, index_path=args.output)
    print(json.dumps({"ok": True, "index": out_path, "entries": count}, ensure_ascii=False, indent=2))
    return 0


def _check_always_on_budget(budgets, repo_root, errors):
    paths = budgets.get("always_on_paths") or []
    max_chars = int(budgets.get("always_on_max_chars") or 0)
    chunks = []
    for rel in paths:
        full = os.path.join(repo_root, rel)
        if not os.path.isfile(full):
            errors.append(f"surface_budgets: missing always-on file '{rel}'")
            continue
        with open(full, encoding="utf-8", errors="replace") as fh:
            text = fh.read()
        if not text.strip():
            errors.append(f"surface_budgets: always-on file '{rel}' is empty")
        chunks.append(text)
    body = "\n\n".join(chunks)
    if max_chars > 0 and len(body) > max_chars:
        errors.append(
            f"surface_budgets: always-on prose is {len(body)} chars, exceeding cap {max_chars} (trim before adding)"
        )
    return body, len(body), max_chars


def _check_skills_surface(budgets, repo_root, always_on_body, errors):
    skills_dir = budgets.get("skills_dir")
    if not skills_dir:
        return 0
    full_dir = os.path.join(repo_root, skills_dir)
    if not os.path.isdir(full_dir):
        errors.append(f"surface_budgets: missing skills_dir '{skills_dir}'")
        return 0
    require_match = bool(budgets.get("require_skill_frontmatter_match", True))
    require_trigger = bool(budgets.get("require_skill_trigger_in_always_on", True))
    checked = 0
    for entry in sorted(os.listdir(full_dir)):
        skill_md = os.path.join(full_dir, entry, "SKILL.md")
        if not os.path.isfile(skill_md):
            continue
        checked += 1
        with open(skill_md, encoding="utf-8", errors="replace") as fh:
            head = fh.read(800)
        if not re.search(r"^description:\s*\S", head, re.M):
            errors.append(f"{skills_dir}/{entry}/SKILL.md: missing frontmatter 'description:'")
        m_name = re.search(r"^name:\s*(\S+)\s*$", head, re.M)
        if require_match and (not m_name or m_name.group(1) != entry):
            got = m_name.group(1) if m_name else None
            errors.append(
                f"{skills_dir}/{entry}/SKILL.md: frontmatter name '{got}' must match directory '{entry}'"
            )
        if require_trigger and always_on_body and entry not in always_on_body:
            errors.append(
                f"{skills_dir}/{entry}/SKILL.md: skill '{entry}' is never named in always-on rules (untriggered dead weight)"
            )
    return checked


def _check_hooks_surface(budgets, repo_root, errors):
    hooks_rel = budgets.get("hooks_file")
    if not hooks_rel:
        return 0
    hooks_full = os.path.join(repo_root, hooks_rel)
    if not os.path.isfile(hooks_full):
        errors.append(f"surface_budgets: missing hooks_file '{hooks_rel}'")
        return 0
    try:
        with open(hooks_full, encoding="utf-8") as fh:
            doc = json.load(fh)
    except json.JSONDecodeError as exc:
        errors.append(f"{hooks_rel}: invalid JSON: {exc}")
        return 0
    if not isinstance(doc, dict) or not doc:
        errors.append(f"{hooks_rel}: must be a non-empty JSON object")
        return 0
    valid_events = set(budgets.get("valid_hook_events") or [])
    hooks_base = os.path.dirname(hooks_full)
    checked = 0
    for hook_name, events in doc.items():
        if not isinstance(events, dict) or not events:
            errors.append(f"{hooks_rel}: hook '{hook_name}' must map to an event object")
            continue
        for event, entries in events.items():
            if valid_events and event not in valid_events:
                errors.append(f"{hooks_rel}: hook '{hook_name}' uses unknown event '{event}'")
            if not isinstance(entries, list) or not entries:
                errors.append(f"{hooks_rel}: {hook_name}.{event} must be a non-empty list")
                continue
            for item in entries:
                checked += 1
                if not isinstance(item, dict) or item.get("type") != "command":
                    errors.append(f"{hooks_rel}: {hook_name}.{event} entry must have type 'command'")
                    continue
                cmd = str(item.get("command", "")).strip()
                if not cmd:
                    errors.append(f"{hooks_rel}: {hook_name}.{event} has empty command")
                    continue
                first_tok = shlex.split(cmd)[0]
                if first_tok.startswith("./"):
                    target = os.path.normpath(os.path.join(hooks_base, first_tok))
                    if not os.path.isfile(target):
                        errors.append(f"{hooks_rel}: {hook_name}.{event} command target '{first_tok}' does not exist")
    return checked


def _check_scripts_compile(budgets, repo_root, errors):
    if not budgets.get("require_scripts_compile", False):
        return 0
    patterns = [
        os.path.join(repo_root, "scripts", "ci", "*.py"),
        os.path.join(repo_root, "scripts", "uat", "*.py"),
        os.path.join(repo_root, ".agents", "skills", "*", "scripts", "*.py"),
    ]
    checked = 0
    for pat in patterns:
        for path in sorted(glob.glob(pat)):
            checked += 1
            with open(path, encoding="utf-8", errors="replace") as fh:
                src = fh.read()
            try:
                compile(src, path, "exec")
            except (SyntaxError, ValueError) as exc:
                errors.append(f"{os.path.relpath(path, repo_root)}: python syntax error: {exc}")
    return checked


def _check_memory_ledger(budgets, repo_root, errors):
    mem_rel = budgets.get("memory_library")
    if not mem_rel:
        return 0
    mem_full = os.path.join(repo_root, mem_rel)
    if not os.path.isfile(mem_full):
        return 0
    try:
        lessons = load_lessons(mem_full)
    except ValueError as exc:
        errors.append(str(exc))
        return 0
    for idx, item in enumerate(lessons, start=1):
        try:
            validate_lesson_entry(item)
        except ValueError as exc:
            errors.append(f"{mem_rel} line {idx}: {exc}")
    return len(lessons)


def audit_manifest(manifest_path, repo_root="."):
    with open(manifest_path, encoding="utf-8") as fh:
        data = json.load(fh)
    items = data.get("components")
    if not isinstance(items, list):
        raise ValueError(f"{manifest_path}: 'components' must be a list")

    budgets = data.get("surface_budgets") or {}
    optional_memory_rel = os.path.normpath(budgets.get("memory_library") or "")
    errors = []
    seen = set()
    checked_paths = 0
    for item in items:
        comp = item.get("component")
        if comp in seen:
            errors.append(f"duplicate component '{comp}'")
            continue
        seen.add(comp)
        try:
            expected = governance_meta(comp)
        except ValueError as exc:
            errors.append(str(exc))
            continue

        check_keys = ("tier", "auto_propose_allowed", "requires_human_approval", "requires_four_eyes")
        if int(data.get("schema_version") or 1) >= 2:
            check_keys = check_keys + ("dimension", "context_cost")

        for key in check_keys:
            if item.get(key) != expected[key]:
                errors.append(
                    f"{comp}: '{key}' is {item.get(key)!r}, expected {expected[key]!r}"
                )

        paths = item.get("repo_paths")
        if not isinstance(paths, list) or not paths:
            errors.append(f"{comp}: 'repo_paths' must be a non-empty list")
            continue
        for rel in paths:
            checked_paths += 1
            if optional_memory_rel and os.path.normpath(rel) == optional_memory_rel:
                continue
            if not os.path.exists(os.path.join(repo_root, rel)):
                errors.append(f"{comp}: missing repo path '{rel}'")

    missing = sorted(ALL_COMPONENTS - seen)
    for comp in missing:
        errors.append(f"missing canonical component '{comp}'")

    always_on_body, always_on_chars, always_on_max = _check_always_on_budget(budgets, repo_root, errors)
    skills_checked = _check_skills_surface(budgets, repo_root, always_on_body, errors)
    hooks_checked = _check_hooks_surface(budgets, repo_root, errors)
    scripts_checked = _check_scripts_compile(budgets, repo_root, errors)
    memory_entries = _check_memory_ledger(budgets, repo_root, errors)

    return {
        "ok": len(errors) == 0,
        "schema_version": data.get("schema_version", 1),
        "manifest": manifest_path,
        "components_declared": len(seen),
        "components_expected": len(ALL_COMPONENTS),
        "paths_checked": checked_paths,
        "always_on_chars": always_on_chars,
        "always_on_max_chars": always_on_max,
        "skills_checked": skills_checked,
        "hooks_checked": hooks_checked,
        "scripts_checked": scripts_checked,
        "memory_entries": memory_entries,
        "errors": errors,
    }


def cmd_audit(args):
    report = audit_manifest(args.manifest, repo_root=args.repo_root)
    print(json.dumps(report, ensure_ascii=False, indent=2))
    return 0 if report["ok"] else 1


def suggest_patches_from_report(report):
    summary = report.get("summary") or {}
    proposals = []

    def add(priority, component, signal, action):
        gov = governance_meta(component)
        proposals.append({
            "priority": priority,
            "signal": signal,
            "action": action,
            "governance": gov,
        })

    warnings = summary.get("semantic_warnings") or {}
    if isinstance(warnings, dict):
        for kind, count in sorted(warnings.items()):
            if count:
                add(
                    "P1",
                    "tool_guidance",
                    f"semantic_warning '{kind}' occurred {count} time(s)",
                    f"Refine SQL tool guidance or project pack hints to eliminate '{kind}' before rerunning probe.",
                )

    failed = int(summary.get("failed") or 0)
    total = int(summary.get("total") or 0)
    if failed > 0:
        rate = failed / max(total, 1)
        add(
            "P0" if rate >= 0.2 else "P1",
            "system_prompt",
            f"{failed}/{total} ({rate:.1%}) dynamic QA cases failed",
            "Inspect failing cases in results[], draft a minimal skill or project-pack edit, and compare via propose-compose.",
        )

    ask_total = int(summary.get("unified_ask_total") or 0)
    ask_passed = int(summary.get("unified_ask_passed") or 0)
    if ask_total > 0 and ask_passed < ask_total:
        add(
            "P0",
            "subagents",
            f"unified /v1/ask passed only {ask_passed}/{ask_total}",
            "Audit routing between intent, RAG, and structured tool lanes before tuning prompt wording.",
        )

    avg_tokens = float(summary.get("avg_tokens_per_sql") or 0.0)
    if avg_tokens > 2500:
        add(
            "P2",
            "tool_guidance",
            f"avg_tokens_per_sql={avg_tokens:.1f} exceeds 2500 token budget",
            "Prune unused table descriptions from the active project pack and add template-first hints.",
        )

    if not proposals and total > 0:
        add(
            "INFO",
            "memory",
            f"all {total} dynamic QA cases passed with no semantic warnings",
            "Record the verified run configuration into qa_memory.jsonl using 'record' or 'propose-compose --record'.",
        )

    return {
        "schema_version": 2,
        "pack": report.get("pack", ""),
        "seed": report.get("seed"),
        "proposal_count": len(proposals),
        "proposals": proposals,
    }


def cmd_suggest_patches(args):
    report = load_metric_report(args.report)
    out = suggest_patches_from_report(report)
    print(json.dumps(out, ensure_ascii=False, indent=2))
    return 0


def cmd_stats(args):
    lessons = load_lessons(args.library)
    by_component = collections.Counter(item.get("component", "unknown") for item in lessons)
    by_scope = collections.Counter(item.get("scope", "unknown") for item in lessons)
    by_decision = collections.Counter(item.get("decision", "unknown") for item in lessons)
    by_verdict = collections.Counter(item.get("verdict", "unspecified") for item in lessons)
    print(json.dumps({
        "library": args.library,
        "total": len(lessons),
        "by_component": dict(sorted(by_component.items())),
        "by_scope": dict(sorted(by_scope.items())),
        "by_decision": dict(sorted(by_decision.items())),
        "by_verdict": dict(sorted(by_verdict.items())),
    }, ensure_ascii=False, indent=2))
    return 0


def build_parser():
    parser = argparse.ArgumentParser(
        description="EAIS offline Harness2 8-component validator, causal lesson library, and Propose-Probe-Compose gate."
    )
    parser.add_argument(
        "--library",
        default=DEFAULT_LIBRARY_PATH,
        help="Path to the JSONL lesson library (default: qa_memory.jsonl).",
    )
    sub = parser.add_subparsers(dest="command", required=True)

    p_rec = sub.add_parser("record", help="Append a verified causal lesson to the JSONL library.")
    p_rec.add_argument("--component", required=True, choices=sorted(ALL_COMPONENTS))
    p_rec.add_argument("--dimension", choices=sorted(VALID_DIMENSIONS), default="")
    p_rec.add_argument("--scope", required=True, choices=sorted(VALID_SCOPES))
    p_rec.add_argument("--decision", required=True, choices=sorted(VALID_DECISIONS))
    p_rec.add_argument("--verdict", choices=sorted(VALID_VERDICTS), default="")
    p_rec.add_argument("--confidence", choices=sorted(VALID_CONFIDENCES), default="medium")
    p_rec.add_argument("--cue", default="", help="Reusable shape-of-situation trigger (not task-specific facts).")
    p_rec.add_argument("--lesson", default="", help="Transferable harness operation naming the component.")
    p_rec.add_argument("--signal", required=True, help="Observed failure or gap.")
    p_rec.add_argument("--change", required=True, help="Targeted harness change tested.")
    p_rec.add_argument("--metric", default="", help="Metric name measured during probe.")
    p_rec.add_argument("--baseline", type=float, default=None)
    p_rec.add_argument("--candidate", type=float, default=None)
    p_rec.add_argument("--evidence", default="", help="Trace, report, or PR reference.")
    p_rec.add_argument("--dry-run", action="store_true", help="Print entry without writing.")
    p_rec.set_defaults(func=cmd_record)

    p_cmp = sub.add_parser(
        "propose-compose",
        help="Compare baseline vs candidate probe reports and emit a governed compose decision.",
    )
    p_cmp.add_argument("--baseline", required=True, help="Baseline JSON report path.")
    p_cmp.add_argument("--candidate", required=True, help="Candidate JSON report path.")
    p_cmp.add_argument("--component", required=True, choices=sorted(ALL_COMPONENTS))
    p_cmp.add_argument("--metric", required=True, help="Numeric metric key in both JSON files.")
    p_cmp.add_argument("--direction", choices=["higher", "lower"], default="higher")
    p_cmp.add_argument("--min-delta", type=float, default=0.01)
    p_cmp.add_argument("--change", required=True, help="Summary of the candidate harness edit.")
    p_cmp.add_argument("--signal", default="", help="Optional failure signal description.")
    p_cmp.add_argument("--cue", default="", help="Optional reusable situation trigger.")
    p_cmp.add_argument("--lesson", default="", help="Optional transferable operation.")
    p_cmp.add_argument("--scope", choices=sorted(VALID_SCOPES), default="universal")
    p_cmp.add_argument("--record", action="store_true", help="Also append result to the library.")
    p_cmp.add_argument("--dry-run", action="store_true", help="Do not write to the library.")
    p_cmp.set_defaults(func=cmd_propose_compose)

    p_list = sub.add_parser("list", help="List stored harness lessons.")
    p_list.add_argument("--component", choices=sorted(ALL_COMPONENTS))
    p_list.add_argument("--scope", choices=sorted(VALID_SCOPES))
    p_list.add_argument("--decision", choices=sorted(VALID_DECISIONS))
    p_list.add_argument("--verdict", choices=sorted(VALID_VERDICTS))
    p_list.set_defaults(func=cmd_list)

    p_stats = sub.add_parser("stats", help="Summarize lesson library counts.")
    p_stats.set_defaults(func=cmd_stats)

    p_idx = sub.add_parser("rebuild-index", help="Regenerate INDEX.md from qa_memory.jsonl.")
    p_idx.add_argument("--output", default="", help="Optional output path for INDEX.md.")
    p_idx.set_defaults(func=cmd_rebuild_index)

    p_audit = sub.add_parser(
        "audit",
        help="Validate the 8-component harness manifest, always-on budget, skills, hooks, scripts, and memory ledger.",
    )
    p_audit.add_argument(
        "--manifest",
        default=DEFAULT_MANIFEST_PATH,
        help="Path to harness_manifest.json (default: .agents/harness_manifest.json).",
    )
    p_audit.add_argument(
        "--repo-root",
        default=".",
        help="Repository root directory for resolving repo_paths.",
    )
    p_audit.set_defaults(func=cmd_audit)

    p_sug = sub.add_parser(
        "suggest-patches",
        help="Synthesize governed 8-component patch proposals from a dynamic_qa_harness JSON report.",
    )
    p_sug.add_argument("--report", required=True, help="Path to dynamic_qa_harness JSON report.")
    p_sug.set_defaults(func=cmd_suggest_patches)

    return parser


def main(argv=None):
    parser = build_parser()
    args = parser.parse_args(argv)
    try:
        return args.func(args)
    except (ValueError, OSError) as exc:
        print(json.dumps({"error": str(exc)}, ensure_ascii=False), file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
