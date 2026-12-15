# EAIS UAT Playbook (7 phases)

Cheap path first: run the API flow, then spend browser-agent tokens only on UI-specific checks.

```bash
cp .env.example .env # fill *_API_KEY; models are pre-set in .env.example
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
