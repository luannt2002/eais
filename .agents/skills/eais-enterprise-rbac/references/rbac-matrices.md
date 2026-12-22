# EAIS Enterprise RBAC — Zero Client-Trust Matrix & Implementation Checklist

## 1. Zero Client-Trust Matrix (FE ↔ BE Field Ownership)
**Golden Rule:** NEVER decode `r.Body` directly into a DB row struct (Mass Assignment). Decode into a minimal `*Input` DTO via `readStrictJSONBody` and derive all security/ownership fields strictly on the Backend.

| Field Category | Examples | Who Controls It | Mandatory BE Enforcement |
|---|---|---|---|
| **Identity & Isolation** | `tenant_id`, `created_by`, `updated_by`, `granted_by`, `owner_sub`, `actor_sub` | **100% Backend** (`Principal`) | Never accept from JSON body; always overwrite from `pr.TenantID` / `pr.ID`. |
| **Context Hints** | `X-Tenant-Hint`, `X-Workspace-Hint` | **Client hint → BE verifies** | Verify against DB membership / 6-layer `CanAccessWorkspace` before assigning `pr.TenantID` / `pr.WorkspaceID` (fail-closed `403`). |
| **Authority & Ceiling** | `role_level`, `owner_role_level`, `owner_org_path`, `actor_org_path`, `scope_all`, `granted_by` | **100% Backend** (`Policy` & DB) | Compute `RoleLevel` from `Policy`; reject `targetLevel > actorLevel` (`403`); non-full-scope callers cannot spoof org paths. |
| **Target Resource IDs** | `{id}` in URL, `resource_id` | **Client selects → BE authorizes** | Always run `ensureWorkspaceAccess` / `EvaluateRecordAccess` on `{id}` before read/mutate. |
| **Business Payload** | `name`, `description`, `status`, `roles[]`, `crud_rights[]`, `reason` | **Client supplies → BE validates** | Strict allowlist (`active\|suspended`, `Policy.Role`, `ValidateCRUDRights`, `IsCRUDSubset`, ASCII slug check). |

## 2. Implementation Checklist
- **Database (`db/migrations/`):** Every multi-tenant table (`eais_tenants`, `eais_tenant_members`, `eais_org_units`, `eais_resource_shares`, `eais_workspaces`, `eais_workspace_members`) MUST have `ENABLE ROW LEVEL SECURITY` + `FORCE ROW LEVEL SECURITY` + `tenant_isolation` policy + explicit `eais_app` grants.
- **Backend (`core/policy/`, `internal/store/pg/`, `internal/httpapi/`):** Register all routes in `internal/httpapi/routes.go` with `requireCap`, `requireHumanCap`, or `requireLevel`; keep `TestMutatingRoutesEnforceRBACMiddleware` green; return `available_roles` from live tenant `Policy`.
- **Frontend (`ui/web/src/`):** Use `useAccess()`, `useCan(cap)`, `useIsAdmin()`, `<Can>`, `<RequireCapability>` backed by `GET /v1/auth/me`. Verify `GET /v1/auth/me` in `AuthCallbackPage.tsx` before navigating. Filter `AppShell.tsx` nav items fail-closed by `anyCapabilities`.
