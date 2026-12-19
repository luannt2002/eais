---
name: eais-harness-evolver
description: Offline 8-component Harness2 evolution protocol (INV vs DOM, Propose-Probe-Compose, KEEP_BASE, and anti-poisoning causal experience reflection) for improving EAIS repo and Bot harnesses without touching frozen model weights or bypassing locked guardrails. Use whenever a bot repeats a failure, switches DB dialect (Postgres/MySQL/MongoDB), fails on generic CRM metadata, or needs systematic offline harness tuning.
---

# EAIS Offline Harness Evolution Protocol (Harness² Standard)

## 1. Core Principle: Evolve the 8-Component Harness, Never Improvise in Production
Never run self-editing loops on live user requests. Run the evolution loop **offline** against reproducible QA/UAT reports, separate **Soft** vs **Locked (4-Eyes)** components, and prefer the cheapest context lever:
`skills (on-demand)` → `scripts (0-token)` → `subagents (input >> output)` → `plugins/hooks (tool-loop)` → `always-on prose (last, hard-capped)`.

## 2. Step-by-Step Evolution Loop (Run in Strict Order)

1. **Audit Surface Before Editing:**
   ```bash
   python3 scripts/uat/harness_library.py audit
   ```
   Verify all 8 components, always-on budget (`always_on_max_chars`), skill frontmatter + triggers, hooks schema, and script compilation are green.

2. **Triage Failing Trajectory into `INV` vs `DOM`:**
   - Read the baseline QA report (`scripts/uat/dynamic_qa_harness.py` or `scripts/uat/agentic_conversation_qa.py`) and run:
     ```bash
     python3 scripts/uat/harness_library.py suggest-patches --report .uat/base.json
     ```
   - Classify the earliest divergence:
     - **`INV` (How the bot works):** wrong SQL dialect syntax, missing `LIMIT`, repeated tool error, skipped verification → fix in `tool_guidance`, `subagents`, or propose 4-eyes review for `scripts`/`plugins`/`guardrails`.
     - **`DOM` (What a practitioner knows):** generic CRM module discriminator forgotten (`module_code='deals'`), wrong JSONB/EAV field mapping, business term ambiguity → fix in `skills` (on-demand) or `memory` (verified `"In this workspace..."` fact via `execution/dataguard.GenericMetadataAdapter`), NOT always-on prose bloat.

3. **Propose ONE Isolated Candidate Edit:**
   - Change **1 component at a time** so attribution is causal (changing 3 components at once makes the result `confounded` and ineligible for `keep`).
   - If the fix touches a 🔒 **Locked** component (`guardrails`, `scripts`, `plugins`, or `execution/dataguard/`), draft the diff with tests and stop for 4-eyes human review.

4. **Probe on the Exact Same Task/Seed:**
   - Re-run the exact same QA seed / suite to produce `.uat/cand.json` under identical model & ENV settings.

5. **Compose (`keep` | `reject` | `KEEP_BASE`):**
   ```bash
   python3 scripts/uat/harness_library.py propose-compose \
     --baseline .uat/base.json --candidate .uat/cand.json \
     --component tool_guidance --metric summary.pass_rate_pct \
     --direction higher --min-delta 1.0 \
     --cue "when querying generic JSONB CRM modules across shared tables" \
     --lesson "compile explicit module discriminator and PhysicalPath via GenericMetadataAdapter" \
     --change "add module discriminator reminder in tool_guidance" --record
   ```
   - If delta is inside the noise band (`inconclusive`), treat **`KEEP_BASE`** as a valid outcome and discard the edit.

6. **Causal Reflection & Index Rebuild:**
   - Never record `decision=keep` with `verdict=confounded` (the CLI blocks it automatically to prevent library poisoning).
   - Rebuild the scannable index:
     ```bash
     python3 scripts/uat/harness_library.py rebuild-index
     ```

## 3. Verification Gate
Before merging any harness evolution change, run:
```bash
./scripts/ci/verify.sh --fast
```
