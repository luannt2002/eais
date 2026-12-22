---
name: eais-enterprise-rbac
description: >-
  Enterprise RBAC, SSO AuthN/AuthZ boundary, numeric Role Level hierarchy,
  Materialized Path org units, Manual Resource Shares, AI Agent CRUD ceiling,
  and synchronized Backend/Frontend permission guard blueprint for EAIS. Use
  whenever designing, auditing, or modifying authentication, roles, workspaces,
  agents, or access-control flows.
---

# EAIS Enterprise RBAC (Layer 1 Router)

## 1. Core Principles (Non-Negotiable)
- **Strict AuthN vs AuthZ:** SSO proves identity only (`sub`, `iss`, `iat`, `exp`). EAIS resolves live membership, roles, numeric `role_level`, `org_unit_path`, `crud_rights`, and `status` (`active` | `suspended`) from PostgreSQL (`FORCE RLS`). Never trust roles in JWT claims.
- **Zero Hardcoded Role Strings:** Use 3 orthogonal axes: `Capability` (function gate), numeric `role_level` (`actor_level > owner_level`; cannot assign `target_level > actor_level`), and `DataScope` (6-layer additive highest-wins `NONE < READ < EDIT < FULL`).
- **Fail-Closed Everywhere:** Unknown status/role/crud/tenant/orgPath error MUST reject (`400`/`401`/`403`/`503`). Zero `regexp` for slugs/paths (use `O(n)` ASCII loops).

## 2. Six-Layer Visibility & AI Agent Ceiling
- **Additive Layers:** `0: SCOPE_ALL` (humans only) → `1: MODULE_GATE_DENY` → `2: OWNER` → `3: WORKSPACE_MEMBER` → `4: ROLE_LEVEL_HIERARCHY` / `ORG_HIERARCHY` (`Materialized Path`) → `5: MANUAL_SHARE` (non-expired).
- **3-Surface Anti-IDOR:** Compile visibility into SQL `WHERE` for lists; run `EvaluateRecordAccess` on detail/mutate; authorize related records via parent.
- **AI Agent Ceiling:** Creation-time `agent.crud_policy ⊆ creator.crud_rights`; Runtime `AgentRights ∩ OwnerRights ∩ CallerRights`; `requireHumanCap` blocks delegated agents from tenant/workspace/member/key admin.
- **Audit & Explainability:** Return `{ allowed, level, role_level, granted_by, reason }` and append every mutation/denial to `AuditChain`.

## 3. Deep Reference & Verify Commands
- Load `.agents/skills/eais-enterprise-rbac/references/rbac-matrices.md` for the **Zero Client-Trust Field Ownership Matrix** and **DB / Backend / Frontend Implementation Checklist**.
```bash
go test -count=1 ./tools/sso-portal/... ./core/auth/... ./core/policy/... ./internal/store/pg/...
go test -count=1 ./internal/httpapi -run "TestSSOLoginMemberGateExplainAndExportFlow|TestGovernanceComplianceExport|TestValidateMemberUpsertFailClosed|TestMutatingRoutesEnforceRBACMiddleware|TestMultiTenantRoutingAndIsolation"
./scripts/ci/verify.sh --fast && ./scripts/ci/fe_gate.sh
```
