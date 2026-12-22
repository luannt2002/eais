# EAIS v1 Pilot — Production Launch Kit

- **Topology:** 1 Active Pod + 1 Cold Standby (`EAIS_MULTI_POD=false`), PostgreSQL 17 + `pgvector` (`FORCE RLS`), `mem_limit: 2g`, `cpus: "2.0"`, `GOMEMLIMIT=1600MiB`.
- **Reverse Proxy:** `client_max_body_size 18m`, `proxy_read_timeout 150s`, `proxy_buffering off` for `/v1/ask/stream`.

---

## 1. PostgreSQL 17 Bootstrap (2 Roles) & `FORCE RLS` Verification

Run once as `postgres` before `docker compose -f deploy/docker-compose.prod.yml run --rm migrate`:

```sql
CREATE ROLE eais_admin WITH LOGIN PASSWORD '<STRONG_ADMIN_PW>' NOSUPERUSER NOCREATEDB NOCREATEROLE;
GRANT CREATE, CONNECT ON DATABASE eais TO eais_admin;
GRANT ALL ON SCHEMA public TO eais_admin;

CREATE ROLE eais_app WITH LOGIN PASSWORD '<STRONG_APP_PW>' NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
GRANT CONNECT ON DATABASE eais TO eais_app;
```

After running `migrate`, verify **both** queries before starting `eais serve`:

```sql
-- 1. eais_app MUST have rolcanlogin=true, rolsuper=false, rolbypassrls=false
SELECT rolname, rolcanlogin, rolsuper, rolbypassrls
FROM pg_catalog.pg_roles
WHERE rolname IN ('eais_admin', 'eais_app');

-- 2. All tenant tables MUST have rls_enabled=true AND force_rls=true
SELECT c.relname, c.relrowsecurity AS rls_enabled, c.relforcerowsecurity AS force_rls
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'public' AND c.relkind = 'r' AND c.relname LIKE 'eais_%'
ORDER BY c.relname;
```

---

## 2. Launch Day Smoke Test (5 Steps)

```bash
export BASE_URL="https://api.example.com"
export OPS_URL="http://127.0.0.1:9090"
export STAFF_TOKEN="<non-admin-jwt>"
```

1. **Health & Metrics (`200`):**
   ```bash
   curl -fsS "$BASE_URL/healthz" && echo ""
   curl -fsS "$BASE_URL/readyz" && echo ""
   curl -fsS "$OPS_URL/metrics" | head -n 20
   ```
2. **Preflight Fail-Fast (must exit `2`):**
   ```bash
   docker run --rm -e EAIS_ENV=prod -e EAIS_SSO_SIGNING_KEY="$(openssl rand -hex 32)" <eais-image-tag> serve
   echo "EXIT_CODE=$?"
   ```
3. **`/v1/ask` Fast-Path & `/v1/ask/stream` SSE:**
   ```bash
   curl -fsS -X POST "$BASE_URL/v1/ask" \
     -H "Authorization: Bearer $STAFF_TOKEN" -H "Content-Type: application/json" \
     -d '{"text":"Báo cáo doanh thu theo chi nhánh tháng này"}' | jq '{outcome, route, trace_id}'

   curl -fsS -N -X POST "$BASE_URL/v1/ask/stream" \
     -H "Authorization: Bearer $STAFF_TOKEN" -H "Content-Type: application/json" \
     -d '{"text":"Báo cáo doanh thu theo chi nhánh tháng này"}' | head -n 12
   ```
4. **4/4 Security Sanity Checks (`403`, `403`, `400`, `503 Retry-After: 2`):**
   ```bash
   curl -s -o /dev/null -w "draft_get=%{http_code}\n" -H "Authorization: Bearer $STAFF_TOKEN" "$BASE_URL/v1/config/draft"
   curl -s -o /dev/null -w "use_draft=%{http_code}\n" -X POST "$BASE_URL/v1/ask/stream" \
     -H "Authorization: Bearer $STAFF_TOKEN" -H "Content-Type: application/json" \
     -H "X-EAIS-Use-Draft: true" -d '{"text":"test"}'
   curl -s -o /dev/null -w "unknown_field=%{http_code}\n" -X POST "$BASE_URL/v1/ask" \
     -H "Authorization: Bearer $STAFF_TOKEN" -H "Content-Type: application/json" \
     -d '{"text":"hi","tenant_id":"other"}'

   PAYLOAD="$(python3 -c 'print("{\"text\":\"x\",\"attachments\":[{\"kind\":\"image\",\"mime_type\":\"image/png\",\"data_uri\":\"data:image/png;base64," + "A"*90000 + "\"}]}")')"
   for i in 1 2 3 4 5 6; do
     curl -s -D - -o /dev/null -X POST "$BASE_URL/v1/ask" \
       -H "Authorization: Bearer $STAFF_TOKEN" -H "Content-Type: application/json" \
       --data-binary "$PAYLOAD" | grep -E "^HTTP/|^Retry-After:" &
   done; wait
   ```
5. **Graceful Shutdown (`SIGTERM` → exit `0` within `30s`):**
   ```bash
   docker kill --signal=SIGTERM <eais-container-id>
   docker logs --tail=30 <eais-container-id>
   ```

---

## 3. Top 5 Mandatory Alerts & `< 5 min` Rollback

| # | Alert | Signal | Threshold | Immediate Action |
|---|---|---|---|---|
| 1 | API 5xx Spike | Reverse proxy / `$OPS_URL/metrics` | `5xx > 2%` for 3m | Check `readyz` PG, panic logs, LLM outage |
| 2 | Persist Fallback | JSON log `trace_persist_fallback` / `usage_persist_fallback` | `> 0` in 5m | Check PG pool/locks; retain stdout logs for billing backfill |
| 3 | Quota Fail-Open | JSON log `quota meter failed, allowing request fail-open` | `> 5` in 5m | Inspect PG connectivity; lower `EAIS_ASK_RPM` if abused |
| 4 | P95 / Failover | P95 `/v1/ask` & `failover:` log | P95 `> 15s` or primary tripped | Verify primary LLM health & fallback latency |
| 5 | RSS / OOM Risk | `container_memory_working_set_bytes` | `> 80%` (`> 1.6GB` / `2GB`) | Lower `EAIS_MAX_ASK_MEDIA_CONCURRENCY=2` or cap media at proxy |

**Rollback (`< 5 min`):**
1. **Image rollback:** Pin previous immutable image tag and run `docker compose -f deploy/docker-compose.prod.yml up -d eais` (migrations are additive; do not run destructive down SQL).
2. **Feature kill-switches:** Set `EAIS_ENABLE_WORKING_BRIEF=false` or `EAIS_MAX_ASK_MEDIA_CONCURRENCY=1` and restart pod (`< 15s`).
3. **Target DB circuit break:** Revoke/disable tenant SQL Vault connection via admin API to fall back cleanly to RAG-only mode.

---

## 4. Go / No-Go Checklist

| Item | Status | Owner |
|---|---|---|
| Core P0/P1 hardening, preflight, `GET /v1/config/draft` `adminOnly`, media semaphore, 30s failover cap | **DONE** | Dev |
| `Dockerfile` (`poppler-utils`, UID `10001`, `/healthz`) & `deploy/` compose/template/runbook | **DONE** | Dev |
| GitHub Actions CI green (**231 Live-PG RLS tests + `go test -race ./...` + FE build**) | **OPS VERIFY** | Release |
| PG 17 2-role bootstrap + `rolsuper=false, rolbypassrls=false` + `FORCE RLS` verified | **OPS RUN** | DBA / SRE |
| `deploy/.env.prod` created from template (`>= 32B` secrets) + `migrate` succeeded | **OPS RUN** | SRE |
| 5-step Launch Smoke Test PASS (all 4 security checks + `SIGTERM` exit `0`) | **OPS RUN** | SRE / QA |
| Top 5 Alerts wired + Live LLM UAT (`model_swap_probe.py` & `prod_suite.py`) PASS | **OPS RUN** | SRE / QA |
