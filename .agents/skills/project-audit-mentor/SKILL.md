---
name: project-audit-mentor
description: >-
  Structured, step-by-step project audit and architecture mentoring workflow
  combining SOLID/Strategy DI with Lauren Tan's "All Code Is Slop (Except Mine)"
  environment-engineering playbook. Use when auditing a codebase, understanding
  system logic phase-by-phase and step-by-step, hunting slop/junk code/anti-patterns,
  turning prose rules into deterministic gates, or refactoring cleanly without band-aid patches.
---

# Project Audit Mentor — Progressive Disclosure Router

Audit the codebase **one complete product Step at a time** so the user understands business logic first, while hunting slop/anti-patterns and pushing fragile prose rules up into deterministic gates.

## Core Mindset ("Slop Is an Environment Problem")
- **Codebase is the Prompt:** Frontload high-signal files; isolate broad searches in subagents.
- **Engineer as Gardener:** Make bad code structurally impossible (types, linters, AST gates) instead of adding prose.
- **Review Proof, Not Code:** Require concrete verification artifacts (failing → passing test, runtime output, or UI screenshot).
- **First Unit by Hand, Then the Lever:** Clean 1 leaf unit manually to set the bar, then codify deterministic checks.

## Non-Negotiable Audit Rules
1. **Product Flows vs. Dev Discipline:** Keep Product Roadmaps strictly in plain user/business language. Put dev rules (lint, line limits, CI) in `.agents/rules/` and `.agents/skills/repo-quality-gate/`, never as "Phase 0" of a product roadmap.
2. **Cohesive Flow Rule:** Split Steps only when users/events can trigger them independently. Tightly coupled chains belong in ONE Step with internal sub-stages.
3. **Thin Composition Root:** `cmd/eais/` is wiring/DI only. Place domain/state/storage logic in its canonical layer (`core/`, `data/`, `intelligence/`, `reliability/`, `execution/`, `observability/`, `internal/store/`) before editing.
4. **Ground Truth & Code-First:** Read architecture docs and entrypoints before naming phases; sketch real types/interfaces instead of abstract plans.
5. **Whole-Step Holistic Gate (Human-First, Non-Go-Native):** Audit **1 full Step (`Step X.Y`) per turn**, then STOP and wait for confirmation.
   - Explain the end-to-end business story with real sample data first, translating Go terms (`context.Context`, `interface`, `*big.Rat`) into universal concepts.
   - End every Step with: (a) 2–3 ordered files to read first, (b) 1–2 concrete `*_test.go` breakpoint lines + 1 CLI command, (c) note that findings were logged to `<project>_audit_findings_report.md`.
6. **Stop-the-Line & Core Codeowners:** Reproduce bugs before editing (`Triage → Repro → Minimal Provable Fix`). Changes to `core/policy/`, `core/contracts/`, `core/auth/`, `pkg/httpsec/`, `pkg/keyvault/`, `internal/store/pg/`, `db/migrations/`, `.repo-gates.json`, or `internal/gates/` require explicit human approval.

## On-Demand Deep Reference (Read Only When Needed)
Load `.agents/skills/project-audit-mentor/references/audit-rubric.md` ONLY when you are:
- Classifying findings into the 4 audit buckets (Good / Logic / Slop-SOLID-BigO / Inverse Pyramid),
- Running an Anti-Cosmetic Refactoring Gate (`Before → After` proof), or
- Performing a major topology/cleanup refactor (Deletion Gate & Anti-Slop Structural Gates).
