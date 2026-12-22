---
name: eais-harness-evolver
description: Offline 8-component Harness2 evolution protocol (INV vs DOM, Propose-Probe-Compose, KEEP_BASE, and anti-poisoning causal experience reflection) for improving EAIS repo and Bot harnesses without touching frozen model weights or bypassing locked guardrails. Use whenever a bot repeats a failure, switches DB dialect (Postgres/MySQL/MongoDB), fails on generic CRM metadata, or needs systematic offline harness tuning.
---

# EAIS Offline Harness Evolution — Progressive Disclosure Router

Never self-edit on live traffic. Evolve the 8-component harness **offline** using the cheapest context lever first:
`skills (on-demand)` → `scripts (0-token)` → `subagents` → `plugins/hooks` → `always-on prose (last, hard-capped)`.

## 6-Step Offline Evolution Loop
1. **Audit Surface:** `python3 scripts/uat/harness_library.py audit`
2. **Triage `INV` vs `DOM`:** `python3 scripts/uat/harness_library.py suggest-patches --report .uat/base.json`
   - `INV` (how the bot works: SQL dialect, `LIMIT`, tool errors) → `tool_guidance` / `subagents` (or 4-eyes for `scripts`/`guardrails`).
   - `DOM` (domain/CRM knowledge: module discriminator, JSONB paths) → on-demand `skills` or verified `memory` (`execution/dataguard`), NEVER always-on prose bloat.
3. **Propose 1 Isolated Edit:** Change **1 component at a time** (multi-component edits are `confounded` and blocked from `keep`). Stop for 4-eyes review if touching Locked components (`guardrails`, `scripts`, `plugins`, `execution/dataguard/`).
4. **Probe Same Seed:** Re-run identical QA seed/model/ENV → `.uat/cand.json`.
5. **Compose (`keep` | `reject` | `KEEP_BASE`):** Run `scripts/uat/harness_library.py propose-compose` (treat `inconclusive` as valid `KEEP_BASE`).
6. **Rebuild Index & Verify:** `python3 scripts/uat/harness_library.py rebuild-index && ./scripts/ci/verify.sh --fast`

## On-Demand Reference
Load `.agents/skills/eais-harness-evolver/references/compose-commands.md` ONLY when running `propose-compose` CLI flags or checking anti-poisoning rules.
