# EAIS UAT Playbook (7 phases)

Cheap path first: run the API flow, then spend browser-agent tokens only on UI-specific checks.

```bash
cp .env.example .env # fill *_API_KEY & *_MODEL (use scripts/uat/model_swap_probe.py to calibrate any new model)
# copy scripts/uat/bot.example.json -> bot.json with tenant, capabilities, and document URL
./scripts/uat/live_up.sh --config bot.json
python3 scripts/uat/api_flow.py --config bot.json   # add --skip-ask to skip LLM calls
```

`.uat/` (gitignored) holds generated SSO passwords. Accounts, all `@uat-human.local`, tenant `uat-human-live`:

| Account | Roles | Use |
|---|---|---|
| root | admin, approver, auditor, director | runs the whole flow alone, no RBAC stalls |
| owner | admin, approver, auditor, director | second full-access login |
| reviewer | approver, auditor | second approver for the 4-eyes rule |
| staff | staff | RBAC 403 and Force Logout |

The browser agent uses the SSO quick-login buttons; no passwords are needed.

## Browser agent rules (learned the hard way)

1. Stage upload files into `<ARTIFACT_DIR>/browser_sandbox/uploads/` immediately before invoking the agent; the directory is wiped after every cross-origin navigation (the SSO hop) and when the agent turn ends. Do all `setInputFiles` calls first, on one origin, before any login hop. If bare filenames fail, read bytes from `references/` and build the `File` in-page.
2. Log in once as `root`; use `reviewer` only for the 4-eyes approval, `staff` only for RBAC checks.
3. Image attachments must stay below the request cap (about 200 KB raw is safe); keep fixture PNGs small.
4. A browser may start with a stale session of another tenant: click `Đăng xuất` first.
5. Report, do not fix; the parent fixes root causes and adds a regression test.

## Action coverage matrix (UI action, API route, expected)

| Phase | UI action | API route | Expected |
|---|---|---|---|
| 1 | SSO login, `/auth/callback` | `GET /v1/auth/me` | 200, `active_tenant` = tenant |
| 1 | Members add / delete (`/access`) | `PUT /v1/members`, `DELETE /v1/members/{sub}` | 200; staff 403 |
| 1 | Agent key create / revoke | `POST /v1/agent-keys` (`name`), `DELETE /v1/agent-keys/{id}` | 201/200; staff 403 |
| 1 | KeyVault rotate-check | `POST /v1/auth/keyvault/rotate-check` | 200 |
| 1 | BYOK add / revoke (`/governance?tab=config`) | `POST /v1/byok/keys`, `DELETE /v1/byok/keys/{provider}` | 200; staff 403 |
| 1 | Force Logout | `POST /v1/auth/sessions/revoke` | 200 then target gets 401 |
| 2 | Upload with valid_from/valid_to | `POST /v1/ingest/upload` | 200, job completed, chunks > 0 |
| 2 | Inspect drawer (`?doc=`) | `GET /v1/documents/{id}/inspect` | 200, URL param set and cleared |
| 2 | Sync URL, delete doc | `POST /v1/ingest/sync-url`, `DELETE /v1/documents/{id}` | 200 |
| 3 | Preset, instructions, templates | `PUT /v1/config/draft`, `GET /v1/config/diff` | 200 |
| 3 | Secret-leak guard | `PUT /v1/config/draft`, `PUT /v1/config` | 422 |
| 3 | Capabilities, publish (hot reload) | `POST /v1/config/publish` | 200, new version |
| 4 | Chat L1 to L6, multimodal, injection | `POST /v1/ask/stream` | 2026 prices only; refusals fail-closed |
| 4 | Copy room link, refresh context | `GET`/`DELETE /v1/rooms/{id}/context` | 200 |
| 4 | X-Ray S0 to S10 | `GET /v1/trace/{id}` | 11 steps |
| 5 | Block Monitor verdicts, AnswerEvalLab | `POST /v1/audit/blocks/{trace}/verdict`, `POST /v1/eval/grade` | 200 |
| 5 | ModelPricingCard, `/analytics` | `PUT /v1/governance/pricing`, `GET /v1/analytics/overview` | 200, VND cost updates |
| 5 | Audit chain, consent, ISO/NĐ13 bundle | `GET /v1/audit/chain`, `POST /v1/audit/consents`, `POST /v1/governance/compliance-export` | VALID CHAIN, `rls_enforced`, `audit_chain.valid` |
| 6 | SQLGuard, MCP, Red-Team, McNemar, Compare | `/v1/tools/sql/validate`, `/v1/mcp`, `/v1/eval/*` | DROP/UPDATE 422; 6/6 blocked |
| 6 | Tool template, binding, execute | `/v1/tools/templates`, `/v1/tools/bindings`, `/v1/tools/execute/{name}` | dry_run 200; metadata IP 422 |
| 6 | Channel config | `PUT /v1/channels/config` | SSRF webhook 422 |
| 6 | Reconcile, ticket resolve, record decide | `/v1/reports/*` | 200 |
| 6 | Approval, 4-eyes, workflow resume | `POST /v1/approvals`, `POST /v1/approvals/{id}/decide`, `GET /v1/workflows/runs` | self-approve 403, reviewer 200, run `resumed` |
| 7 | Config rollback, logout, tenant isolation | `POST /v1/config/versions/{v}/rollback` | 200; foreign tenant blocked |

## Known gaps found by the 2026-12-15 run

- No UI action creates a durable workflow run bound to an approval, so `WorkflowRunsCard` stays empty after a UI-only approval (API-level flow covers it).
- Stale red lint banner remains after a valid draft save until publish.
- A room link opened in a new tab shows the stored message count but renders an empty turn list.
- Short follow-up answers can omit the price (L3 `loai do pin bao nhieu`).

---

## Enterprise Launch, High-Trust Verification & 3-Minute Executive Demo

### 1. Pre-Release High-Trust Gate (Anti-Oracle Verification)
```bash
# 5-step fast gate (gofmt, AST, Core Codeowners, internal/gates, fe_gate, agents_gate, sealed oracle spec, model-config ENV)
./scripts/ci/verify.sh --fast

# Full release gate (+ go vet, go test -race + skip-gate, isolated Mutation Testing >= 85% on sqlguard/policy/dlp, FE build)
./scripts/ci/verify.sh --full

# Native Go Fuzzing on security & exact-math boundaries
go test -fuzz=FuzzSQLGuardReadOnlyInvariants -fuzztime=5s ./execution/sqlguard
go test -fuzz=FuzzDLPScrubIdempotenceAndSecretMask -fuzztime=5s ./reliability/validation
go test -fuzz=FuzzDecimalExactArithmeticProperties -fuzztime=5s ./core/decimal
go test -fuzz=FuzzInspectRawImageBytesAndRecoverModelJSON -fuzztime=5s ./intelligence/models

# Universal Multi-Tenant Workflow + RAGAS + Load SLO
python3 scripts/uat/prod_suite.py --all-tenants --suite all --auto-golden 30 --eval-workers 6 --pass-k 3 --concurrency 30
```

### 2. Onboarding Any New Real Tenant (7-Day Dogfooding Protocol)
1. **Freeze core architecture** for 7 days; focus strictly on real user friction.
2. **Collect 30–50 real customer questions** from the last 30 days of support/sales chat (human-authored answers, NOT AI-invented) and save to `.uat/<tenant>.golden.json`.
3. **Run daily 15-minute triage** on `/evidence` (**Block Monitor**) + `TraceXRayDrawer`: fix only real `SUSPECTED_FALSE_BLOCK`, multi-turn clarification misses, and UX friction, then lock each fixed question into `.uat/<tenant>.golden.json`.

### 3. 3-Minute Executive Demo Script (Proving All 4 Enterprise Value Pillars)
1. **Minute 1 — Zero Wrong Price / Stale Policy:** Ask the same fee question at two effective dates (`2025` vs `2026`), then upload two CSVs in `/operations` (**Batch Reconcile `*big.Rat`**) to surface exact discrepancies down to `1 VND`.
2. **Minute 2 — Zero Secret / PII Leak:** Paste CCCD + API key (`sk-or-v1-...`) + Prompt Injection into `/query` → blocked/redacted in `< 50ms` with `0` LLM tokens.
3. **Minute 3 — Zero Cross-Tenant Leak & Rogue Action:** Switch between `staff` and `admin` → `staff` cannot access admin screens (`403`), self-approval returns `403`, second reviewer approves (`200`) → sandboxed execution + durable workflow resumes → export **ISO/NĐ13 Compliance Bundle** (`audit_chain.valid = true`).
