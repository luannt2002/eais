---
name: eais-ui-flow-qa
description: Real-user browser and Playwright QA harness for testing the EAIS Web Console (ui/web) end-to-end across Auth/SSO, Ingest, Query/SSE, TraceXRayDrawer PII audit, WorkingBrief, Admin multi-tab crash sweeps, and Staff RBAC isolation. Use whenever running live UI QA, verifying Staging/Pilot readiness, or writing Playwright smoke specs.
---

# EAIS UI & End-to-End Flow QA Harness (Layer 1 Router)

## 1. Ground Rules & Frozen Scope
- Operate the real browser (`http://localhost:5173` via `scripts/dev/start-stack.sh` or `$STAGING_URL`), never mock UI stubs.
- **Zero Tolerance:** `0` uncaught JS console errors, `0` HTTP 5xx, `0` white screens, `0` `?tenant=` URLs, `0` PII fragments in trace JSON.
- **Cross-Domain OIDC Upload Rule:** OIDC redirects (`:5173 -> :4174 -> :5173`) wipe sandboxed upload dirs. Always complete SSO login first, land on `/ingest`, then stage upload files (`valid_report.csv`, `dirty_vn_money.csv`, `bad_format.exe`) in a single-domain turn.
- **Ignore v1.1 Frozen Scope:** MySQL/MongoDB live connectors, multi-step DAG Workflow, 2-way Vision, external Chat Ingress, and OCR on image-only scanned PDFs.

## 2. Execution Flow
1. Load `.agents/skills/eais-ui-flow-qa/references/qa-7-flow-matrix.md` and run all 7 flows (`A`–`G`) in order using 1 `admin` + 1 restricted `staff` account.
2. For full Staging sign-off, cross-check `docs/architecture.md` and `scripts/uat/prod_suite.py`.
3. Report:
   - Per-screen results table (`Page | Action | PASS/FAIL/UX-ISSUE/BEHIND-FLAG | HTTP/Console | Notes`).
   - Bugs triaged by `P0` (crash/5xx/RBAC/tenant leak), `P1` (PII/math/core flow), `P2` (UX polish) with exact repro steps, trace ID, and screenshot.
