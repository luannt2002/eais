---
name: eais-ui-flow-qa
description: Real-user browser and Playwright QA harness for testing the EAIS Web Console (ui/web) end-to-end across Auth/SSO, Ingest, Query/SSE, TraceXRayDrawer PII audit, WorkingBrief, Admin multi-tab crash sweeps, and Staff RBAC isolation. Use whenever running live UI QA, verifying Staging/Pilot readiness, or writing Playwright smoke specs.
---

# EAIS UI & End-to-End Flow QA Harness

## 1. High-Trust Mindset & Frozen Scope
- Test like a real enterprise user on a live browser (`http://localhost:5173` or `$STAGING_URL`), never via mocked UI stubs.
- Zero tolerance for **uncaught JS console errors**, **HTTP 5xx responses**, **blank white screens**, **`?tenant=` URL pollution**, or **PII fragments in trace JSON**.
- **Ignore v1.1 Frozen Scope (do NOT file false bugs):** MySQL/MongoDB live connectors, multi-step DAG Workflow (`/v1/workflows/runs`), 2-way Vision analysis, external Chat Ingress webhooks, and OCR on image-only scanned PDFs.

## 2. Environment & Upload Staging Rules
1. **Local Real Stack:** Boot via `scripts/dev/start-stack.sh` (`SSO :4174`, `Backend :8080`, `Web Console :5173`, backed by live PostgreSQL and `.env.live`). Never write mock auth/backend scripts.
2. **Cross-Domain OIDC Upload Rule:** OIDC login redirects (`localhost:5173` -> `127.0.0.1:4174` -> `localhost:5173`) clear sandboxed upload directories. **Always complete SSO login first**, land on `/ingest`, and stage upload fixtures (`valid_report.csv`, `dirty_vn_money.csv`, `bad_format.exe`) in a single-domain turn before uploading.
3. **Accounts Required:** At least 1 `admin` account and 1 `staff` account locked to a restricted org/workspace set (plus 2 distinct tenants when verifying tenant isolation).

## 3. Mandatory 7-Flow QA Protocol (Run in Order)

| Flow | Pages / Endpoints | Mandatory Checks & Traps to Catch |
|---|---|---|
| **A. Auth & Session** | `LoginPage` (`/login`), SSO `/authorize` | Wrong password returns `401` with friendly error, keeps username intact, leaks no stack/secret. Valid `admin` login redirects cleanly; `F5` reload preserves session. |
| **B. Ingest & Dirty Data** | `IngestPage` (`/ingest`), `POST /v1/ingest/upload` | Upload valid CSV/PDF -> `200` + `completed` + file dropzone resets automatically. Upload `.exe` -> `400` friendly error. **Distinction check:** verify UI clearly notes `/v1/ingest/upload` is RAG document ingest while tabular money Quarantine runs via `/v1/ingest` + `sources.yaml`. |
| **C. Query, SSE & Citations** | `QueryPage` (`/query`), `EvidencePage` (`/evidence`), `/v1/ask/stream` | In-scope question streams smoothly via SSE without hanging, shows citations, clicking trace opens `EvidencePage` `S0`–`S10`. Out-of-scope refuses without hallucinating. Clarification bubble (`CLARIFICATION_REQUIRED`) must NOT duplicate question text twice. |
| **D. Deep PII Audit in Trace** | `QueryPage` + `TraceXRayDrawer` (`"JSON gốc"`) | Send fake VN PII (`"SDT 0912 345 678, CCCD 079203001234"`). Verify **both** chat reply AND `TraceXRayDrawer` -> `"JSON gốc"` (`decision.normalized` + `S2 normalize` output) contain **zero** raw PII and **zero** stripped/split fragments (`79203001234`, `0912`, `345`, `678`). |
| **E. WorkingBrief (Flag-Aware)** | `QueryPage` (`"Bộ nhớ (Brief)"` tab), `/v1/brief` | If `GET /v1/brief` returns `404` (`EAIS_ENABLE_WORKING_BRIEF=false`), verify UI explains flag cleanly and mark `BEHIND-FLAG`. If enabled, run 4-turn budget conflict (`500tr` -> `700tr` -> `"giữ mức cũ"`) + PII `422` check. |
| **F. Admin Multi-Tab Crash Sweep** | `AccessPage`, `WorkspacesPage`, `GovernancePage`, `AnalyticsPage`, `OperationsPage` | Click **EVERY** tab on every admin page (especially `/operations?tab=connectors`, `/governance` 5 tabs, `/access` 4 tabs) and trigger search/filter controls. Catch `null.length` / `.map` crashes when an API returns empty/null arrays. |
| **G. Staff RBAC Isolation** | Logout `admin` -> Login `staff` | Verify tenant switcher hides unauthorized orgs. Navigate directly by URL to `/access`, `/governance`, `/operations`, `/bots`. Verify admin-only controls are hidden (no `"Tạo mới"` workspace link in sidebar, no `"Chạy trên bản nháp"` toggle in `EvidencePage`). |

## 4. Defect Classification & Required Output
1. **Per-Screen Results Table:** `Page | Action | Result (PASS / FAIL / UX-ISSUE / BEHIND-FLAG) | HTTP/Console Errors | Notes`
2. **Severity Triage:**
   - `P0 (Launch Blocker)`: White-screen crash, HTTP 5xx, auth/RBAC bypass, cross-tenant data leak.
   - `P1 (Fix Before Pilot)`: PII/secret leak in answer/trace/log, wrong numeric math, broken core upload/query path.
   - `P2 (UX Polish)`: Duplicate text, stale form inputs, misleading non-admin links/toggles.
3. **Mandatory Proof:** Every `FAIL` must include exact URL, account, payload/steps to reproduce, console/network error, and screenshot path. Reference `docs/EAIS_PROD_TEST_ACTIONS_AND_REVIEW.md` for the full 37-action Staging checklist.
