---
name: eais-enterprise-rbac
description: >-
  Enterprise RBAC, SSO AuthN/AuthZ boundary, numeric Role Level hierarchy,
  Materialized Path org units, Manual Resource Shares, AI Agent CRUD ceiling,
  and synchronized Backend/Frontend permission guard blueprint for EAIS. Use
  whenever designing, auditing, or modifying authentication, roles, workspaces,
  agents, or access-control flows.
---

# EAIS Enterprise RBAC — Standard Permission Architecture Skill

Use this skill as the single source of truth whenever designing, auditing, or modifying authentication, roles, workspaces, agents, or access control across DB, Go Backend, and React Frontend.

---

## 1. Non-Negotiable Core Principles

1. **Strict AuthN vs. AuthZ Separation:**
   - **SSO / IdP (AuthN):** Only proves identity (`sub`, `iss`, `iat`, `exp`, signature). Never store user passwords in EAIS, never allow self-signup, and never trust roles/permissions embedded in JWT claims.
   - **EAIS (AuthZ):** Resolves live membership, roles, numeric `role_level`, `org_unit_path`, `crud_rights`, and `status` (`active` / `suspended`) from PostgreSQL (`FORCE ROW LEVEL SECURITY`) so revocations and demotions take effect immediately.

2. **Zero Hardcoded Role Names (Numeric `role_level` + Capabilities Only):**
   - **FORBIDDEN:** Checking literal role strings like `"admin"`, `"manager"`, `"staff"`, `"super_admin"` in Go middleware, SQL queries, or React components.
   - **REQUIRED:** Separate **3 orthogonal axes**:
     - **Axis 1 — Function Gate (`Capability`):** What action is allowed (`workspaces.manage`, `members.manage`, `rbac.manage`, `compliance.export`, `approvals.decide`, `config.manage`, `sql.admin`, `documents.manage`).
     - **Axis 2 — Authority Hierarchy (Numeric `role_level`):** Integer level defined in Policy (e.g., `1000` > `100` > `50` > `10`). Higher numeric levels automatically outrank and see resources of lower levels (`actor_level > owner_level`). A user can NEVER assign a role with `target_level > actor_level`.
     - **Axis 3 — Data Scope (`DataScope`):** Multi-layer record visibility (see Section 2).

3. **Fail-Closed Everywhere:**
   - Unknown `status`, unknown `role`, unknown `crud_right`, missing `tenant_id`, missing `auditChain`, or empty FE capabilities MUST reject (`400`/`401`/`403`/`503`) — never silently coerce to `"active"` or `allow`.
   - Zero `regexp` for simple slugs/identifiers (`workspace_id`, `org_unit_path`); use deterministic `O(n)` ASCII byte-loop validators.

---

## 2. Six-Layer Additive Highest-Wins Visibility (SQL-First Anti-IDOR)

Evaluate record/workspace visibility using additive highest-wins (`NONE < READ < EDIT < FULL`) with **no nested deny rules**:

1. **Layer 0 — Full-Scope Bypass (`SCOPE_ALL`):** Human principal whose role has `scope: all` (delegated AI Agents NEVER inherit `SCOPE_ALL`).
2. **Layer 1 — Module / Capability Hard Gate (`MODULE_GATE_DENY`):** If the principal lacks the required module capability, deny immediately (`403`) — all lower sharing layers are skipped.
3. **Layer 2 — Ownership (`OWNER`):** `record.created_by == principal.ID` → `FULL`.
4. **Layer 3 — Explicit Membership (`WORKSPACE_MEMBER`):** Active row in `eais_workspace_members` for `(tenant_id, workspace_id, sso_sub)`.
5. **Layer 4 — Numeric Role-Level & Org Hierarchy (`ROLE_LEVEL_HIERARCHY` / `ORG_HIERARCHY`):**
   - Numeric: `actor_role_level > record.owner_role_level`.
   - Org Tree (`Materialized Path` with `text_pattern_ops` index): `length(record.owner_org_path) > length(actor_org_path) AND record.owner_org_path LIKE actor_org_path || '%'`.
6. **Layer 5 — Manual Resource Share (`MANUAL_SHARE`):** Non-expired row in `eais_resource_shares` (`expires_at IS NULL OR expires_at > now()`).

**3-Surface Anti-IDOR Rule:**
- **List / Search / Export:** Compile visibility directly into the SQL `WHERE` clause (never query-all-then-filter in Go).
- **Detail / Mutate:** Run centralized `EvaluateRecordAccess` / capability check before reading or writing.
- **Related Records (attachments, comments, logs):** Authorize against parent resource; fail-closed if unmapped.

---

## 3. AI Agent & Delegation Ceiling

When a human member creates or invokes an AI Agent inside a Workspace:
- **Creation-Time Ceiling:** `agent.crud_policy ⊆ creator.crud_rights` (`policy.IsCRUDSubset`). Reject `403` if the member tries to grant `update`/`delete`/`export` they do not hold.
- **Runtime Live Intersection:** `EffectiveRights = AgentRights ∩ CurrentOwnerRights ∩ CurrentCallerRights`. If the owner is later demoted or suspended, all of their Agents automatically lose those rights immediately.
- **Human-Only Gate (`requireHumanCap`):** Delegated AI Agents are strictly blocked from creating tenants, deleting workspaces, managing members, or modifying BYOK/agent keys.

---

## 4. Explainability & 100% Audit Trail

- Every access evaluation MUST return structured explainability: `{ allowed, level, role_level, granted_by, reason }` (exposed in `GET /v1/auth/me` as `access_explain` and `POST /v1/rbac/explain`).
- Every mutation (workspace, member, org unit, share, agent, compliance export) and access denial MUST record an entry in `AuditChain` with both actor and target identities.

---

## 5. Zero Client-Trust Matrix (FE ↔ BE Field Ownership Rule)

**Golden Rule:** NEVER decode `r.Body` directly into a `pgstore.*Row` database struct (Mass Assignment vulnerability). Always decode into a dedicated minimal `*Input` DTO containing ONLY client-editable fields, and derive all security/ownership fields strictly on the Backend.

| Field Category | Examples | Who Controls It | Mandatory BE Enforcement |
|---|---|---|---|
| **Identity & Isolation** | `tenant_id`, `created_by`, `updated_by`, `granted_by`, `owner_sub`, `actor_sub` | **100% Backend** (from verified `Principal`) | Never accept from JSON body; always overwrite from `pr.TenantID` / `pr.ID`. |
| **Context Hints** | `X-Tenant-Hint`, `X-Workspace-Hint` | **Client hints → Backend verifies** | Never trust blindly; verify against DB membership / 6-layer `CanAccessWorkspace` before assigning `pr.TenantID` / `pr.WorkspaceID` (fail-closed `403`). |
| **Authority & Ceiling** | `role_level`, `owner_role_level`, `owner_org_path`, `actor_org_path`, `scope_all`, `granted_by` | **100% Backend** (from `Policy` & DB) | Compute `RoleLevel` from `Policy`; reject `targetLevel > actorLevel` (`403`); non-full-scope callers cannot spoof `owner_org_path` or `actor_org_path`. |
| **Target Resource IDs** | `{id}` in URL (`/v1/workspaces/{id}/members`), `resource_id` | **Client selects → Backend authorizes** | Always run `ensureWorkspaceAccess` / `EvaluateRecordAccess` on `{id}` before reading or mutating (prevents IDOR). |
| **Business Payload** | `name`, `description`, `status`, `roles[]`, `crud_rights[]`, `reason` | **Client supplies → Backend validates** | Strict allowlist validation (`active\|suspended`, `Policy.Role`, `ValidateCRUDRights`, `IsCRUDSubset`, ASCII slug check — 0 `regexp`). |

---

## 6. Implementation Checklist (DB · Backend · Frontend)

### Database (`db/migrations/`)
- Every multi-tenant table MUST enable `ENABLE ROW LEVEL SECURITY` + `FORCE ROW LEVEL SECURITY` + `tenant_isolation` policy + explicit `eais_app` grants.
- Key tables: `eais_tenants`, `eais_tenant_members`, `eais_org_units`, `eais_resource_shares`, `eais_workspaces`, `eais_workspace_members`.

### Backend (`core/policy/`, `platform/pgstore/`, `internal/httpapi/`)
- Register all routes in `internal/httpapi/routes.go` using `s.requireCap(cap, h)`, `s.requireHumanCap(cap, h)`, or `s.requireLevel(minLevel, h)`.
- Keep AST gate `TestMutatingRoutesEnforceRBACMiddleware` 100% green so no mutating route can bypass RBAC.
- Return `available_roles` from live tenant `Policy` on member endpoints so FE never hardcodes role lists.

### Frontend (`ui/web/src/`)
- **Single Source of Truth:** Use `useAccess()`, `useCan(cap)`, `<Can capability="...">`, and `<RequireCapability anyOf={[...]}>` backed by `GET /v1/auth/me`.
- **SSO Callback Gate:** Verify `GET /v1/auth/me` inside `AuthCallbackPage.tsx` before navigating to `/`; on `401`/`403`, log out and display a clear actionable error message.
- **Menu & Route Protection:** Filter `AppShell.tsx` nav items fail-closed by `anyCapabilities` (never `if (roles.length === 0) return true`), and wrap privileged routes in `<RequireCapability>`.
- **Zero Hardcoded Lists & Full Design Tokens:** Populate role/org/member selectors from live API responses and style strictly with Design Tokens (`bg-surface`, `bg-surface-muted`, `border-line`, `text-ink`, `rounded-control`).

---

## 6. Mandatory Verification Commands

```bash
go test -count=1 ./tools/sso-portal/... ./core/auth/... ./core/policy/... ./platform/pgstore/...
go test -count=1 ./internal/httpapi -run "TestSSOLoginMemberGateExplainAndExportFlow|TestGovernanceComplianceExport|TestValidateMemberUpsertFailClosed|TestMutatingRoutesEnforceRBACMiddleware|TestMultiTenantRoutingAndIsolation"
./scripts/ci/verify.sh --fast && ./scripts/ci/fe_gate.sh
cd ui/web && bun run typecheck && bun run build
```
