import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BookmarkPlus, CheckCircle2, Database, Play, ShieldAlert, Upload } from 'lucide-react'
import { useState } from 'react'
import { ApiError } from '../../api/client'
import {
  deleteSQLConnection,
  getSQLConnection,
  getSQLTemplates,
  postSQLConnection,
  postSQLIntrospect,
  postSQLPlan,
  postSQLTemplateSave,
  type SQLPlanResp,
  type SQLSchemaSnapshot,
  type SQLTemplateItem,
} from '../../api/operations'
import { useSessionStore } from '../../store/session'

export function ProjectAgentStudioCard() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const qc = useQueryClient()
  const [dsnEnv, setDsnEnv] = useState('EAIS_PROJECT_RO_DSN')
  const [connMode, setConnMode] = useState<'vault' | 'env'>('vault')
  const [dbHost, setDbHost] = useState('')
  const [dbPort, setDbPort] = useState('5432')
  const [dbName, setDbName] = useState('')
  const [dbUser, setDbUser] = useState('')
  const [dbPassword, setDbPassword] = useState('')
  const [connNotice, setConnNotice] = useState<string | null>(null)
  const [tablesText, setTablesText] = useState('customers, orders')
  const [writePolicy, setWritePolicy] = useState<'read_only' | 'templated_with_approval'>('read_only')
  const [schema, setSchema] = useState<SQLSchemaSnapshot | null>(null)
  const [sessionId, setSessionId] = useState('ui-project-sess-1')
  const [question, setQuestion] = useState('Thống kê số lượng bản ghi trong 7 ngày gần nhất')
  const [requireConfirm, setRequireConfirm] = useState(true)
  const [dryRun, setDryRun] = useState(true)
  const [planResp, setPlanResp] = useState<SQLPlanResp['plan'] | null>(null)
  const [errMsg, setErrMsg] = useState<string | null>(null)
  const [promotedId, setPromotedId] = useState<string | null>(null)

  const promoteTemplate = useMutation({
    mutationFn: () => {
      if (!planResp?.sql) throw new Error('Chưa có SQL để lưu template')
      const cleanSQL = planResp.sql.replace(/^SELECT \* FROM \((.*)\) AS _eais_ro_query LIMIT \d+$/i, '$1')
      const id = `tpl_${Date.now()}`
      return postSQLTemplateSave(
        { baseUrl, token, tenantHint },
        {
          id,
          name: question.trim().slice(0, 60),
          human_logic_template: planResp.human_logic || question.trim(),
          sql_template: cleanSQL,
          allowed_tables: planResp.tables?.length ? planResp.tables : allowedTables,
          parameters: [],
        },
      )
    },
    onSuccess: (res) => {
      setPromotedId(res.template.id)
      void qc.invalidateQueries({ queryKey: ['sql-templates'] })
    },
  })

  const allowedTables = tablesText
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)

  const templatesQuery = useQuery({
    queryKey: ['sql-templates', baseUrl, token, tenantHint],
    queryFn: () => getSQLTemplates({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0,
  })

  const connQuery = useQuery({
    queryKey: ['sql-connection', baseUrl, token, tenantHint],
    queryFn: () => getSQLConnection({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0,
  })

  const saveConn = useMutation({
    mutationFn: (testOnly: boolean) =>
      postSQLConnection(
        { baseUrl, token, tenantHint },
        {
          host: dbHost.trim(),
          port: Number(dbPort) || 5432,
          database: dbName.trim(),
          user: dbUser.trim(),
          password: dbPassword,
          sslmode: 'disable',
          test_only: testOnly,
        },
      ),
    onSuccess: (res) => {
      setErrMsg(null)
      setConnNotice(res.tested ? `Kết nối Read-Only hợp lệ: ${res.db_target} (${res.db_user})` : `Đã mã hóa & lưu vào Vault: ${res.db_target}`)
      if (!res.tested) {
        setDbPassword('')
        void qc.invalidateQueries({ queryKey: ['sql-connection'] })
      }
    },
    onError: (e) => {
      setConnNotice(null)
      setErrMsg(e instanceof ApiError ? e.message : 'Kết nối DB thất bại')
    },
  })

  const removeConn = useMutation({
    mutationFn: () => deleteSQLConnection({ baseUrl, token, tenantHint }),
    onSuccess: () => {
      setConnNotice('Đã xóa kết nối DB khỏi Vault')
      void qc.invalidateQueries({ queryKey: ['sql-connection'] })
    },
  })

  const introspect = useMutation({
    mutationFn: () =>
      postSQLIntrospect(
        { baseUrl, token, tenantHint },
        { dsn_env: connMode === 'env' ? dsnEnv.trim() : undefined, allowed_tables: allowedTables },
      ),
    onSuccess: (res) => {
      setErrMsg(null)
      setSchema(res.schema)
    },
    onError: (e) => {
      setErrMsg(e instanceof ApiError ? e.message : 'Không kết nối được DB')
    },
  })

  const plan = useMutation({
    mutationFn: (opts?: { confirm?: boolean; time_text?: string }) =>
      postSQLPlan(
        { baseUrl, token, tenantHint },
        {
          session_id: sessionId.trim() || undefined,
          question: question.trim(),
          dsn_env: dryRun ? undefined : dsnEnv.trim() || undefined,
          schema: schema ?? { tables: allowedTables.map((name) => ({ name, columns: [{ name: 'id', data_type: 'bigint' }] })) },
          allowed_tables: allowedTables,
          require_confirmation: requireConfirm,
          confirm: opts?.confirm,
          time_text: opts?.time_text,
          dry_run: dryRun,
        },
      ),
    onSuccess: (res) => {
      setErrMsg(null)
      setPlanResp(res.plan)
    },
    onError: (e) => {
      setErrMsg(e instanceof ApiError ? e.message : 'Lập kế hoạch SQL thất bại')
    },
  })

  const handleImportPack = async (file: File | undefined) => {
    if (!file) return
    try {
      const raw = JSON.parse(await file.text()) as {
        dsn_env?: string
        allowed_tables?: string[]
        write_policy?: 'read_only' | 'templated_with_approval'
        tables_semantic?: SQLSchemaSnapshot['tables']
        relationships?: SQLSchemaSnapshot['relationships']
        business_rules?: string[]
        sql_templates?: SQLTemplateItem[]
      }
      if (raw.dsn_env) setDsnEnv(raw.dsn_env)
      if (raw.allowed_tables?.length) setTablesText(raw.allowed_tables.join(', '))
      if (raw.write_policy) setWritePolicy(raw.write_policy)
      if (raw.tables_semantic?.length) {
        setSchema({ tables: raw.tables_semantic, relationships: raw.relationships, business_rules: raw.business_rules })
      }
      if (raw.sql_templates?.length) {
        for (const tpl of raw.sql_templates) {
          await postSQLTemplateSave({ baseUrl, token, tenantHint }, tpl)
        }
        void qc.invalidateQueries({ queryKey: ['sql-templates'] })
      }
      setErrMsg(null)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'File Project Pack JSON không hợp lệ')
    }
  }

  return (
    <section className="rounded-card border border-line bg-surface p-4 shadow-card space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-semibold text-ink">
          <Database className="h-4 w-4 text-accent" />
          Project Agent Studio (Scope DB · Introspect · Hỏi thử Multi-Step)
        </div>
        <label className="inline-flex items-center gap-1.5 rounded-control border border-line bg-surface px-2.5 py-1 text-[11px] font-medium text-ink hover:bg-slate-50 cursor-pointer">
          <Upload className="h-3.5 w-3.5" />
          Import Project Pack JSON
          <input
            type="file"
            accept=".json"
            className="hidden"
            onChange={(e) => void handleImportPack(e.target.files?.[0])}
          />
        </label>
      </div>

      <div className="rounded-control border border-line bg-slate-50/70 p-3 space-y-2 text-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setConnMode('vault')}
              className={`rounded-control px-2.5 py-1 font-medium cursor-pointer ${connMode === 'vault' ? 'bg-slate-900 text-white' : 'border border-line bg-surface text-ink'}`}
            >
              Kết nối DB trực tiếp (Vault AES-256)
            </button>
            <button
              type="button"
              onClick={() => setConnMode('env')}
              className={`rounded-control px-2.5 py-1 font-medium cursor-pointer ${connMode === 'env' ? 'bg-slate-900 text-white' : 'border border-line bg-surface text-ink'}`}
            >
              Biến môi trường (dsn_env)
            </button>
          </div>
          {connQuery.data?.configured && (
            <span className="inline-flex items-center gap-1.5 text-[11px] text-emerald-700 font-medium">
              <CheckCircle2 className="h-3.5 w-3.5" />
              {connQuery.data.mode === 'vault' ? `Vault: ${connQuery.data.db_target}` : `ENV: ${connQuery.data.dsn_env}`}
              {connQuery.data.mode === 'vault' && (
                <button type="button" onClick={() => removeConn.mutate()} className="ml-1 underline text-rose-600 cursor-pointer">
                  Xóa
                </button>
              )}
            </span>
          )}
        </div>

        {connMode === 'vault' && (
          <div className="grid grid-cols-1 md:grid-cols-12 gap-2">
            <input type="text" value={dbHost} onChange={(e) => setDbHost(e.target.value)} placeholder="Host (vd: 127.0.0.1)" className="md:col-span-3 rounded-control border border-line bg-surface px-2.5 py-1.5 font-mono" />
            <input type="text" value={dbPort} onChange={(e) => setDbPort(e.target.value)} placeholder="Port (5432)" className="md:col-span-1 rounded-control border border-line bg-surface px-2 py-1.5 font-mono" />
            <input type="text" value={dbName} onChange={(e) => setDbName(e.target.value)} placeholder="Database" className="md:col-span-2 rounded-control border border-line bg-surface px-2.5 py-1.5 font-mono" />
            <input type="text" value={dbUser} onChange={(e) => setDbUser(e.target.value)} placeholder="User (read-only)" className="md:col-span-2 rounded-control border border-line bg-surface px-2.5 py-1.5 font-mono" />
            <input type="password" value={dbPassword} onChange={(e) => setDbPassword(e.target.value)} placeholder="Password" className="md:col-span-2 rounded-control border border-line bg-surface px-2.5 py-1.5 font-mono" />
            <div className="md:col-span-2 flex gap-1.5">
              <button
                type="button"
                disabled={saveConn.isPending || !dbHost.trim() || !dbName.trim() || !dbUser.trim()}
                onClick={() => saveConn.mutate(true)}
                className="flex-1 rounded-control border border-line bg-surface px-2 py-1.5 font-medium hover:bg-slate-100 disabled:opacity-50 cursor-pointer"
              >
                Test
              </button>
              <button
                type="button"
                disabled={saveConn.isPending || !dbHost.trim() || !dbName.trim() || !dbUser.trim()}
                onClick={() => saveConn.mutate(false)}
                className="flex-1 rounded-control bg-slate-900 px-2 py-1.5 text-white font-medium hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
              >
                Lưu Vault
              </button>
            </div>
          </div>
        )}
        {connNotice && <div className="text-[11px] text-emerald-700 font-medium">{connNotice}</div>}
      </div>

      <div className="grid grid-cols-1 md:grid-cols-12 gap-2 text-xs">
        {connMode === 'env' && (
          <input
            type="text"
            value={dsnEnv}
            onChange={(e) => setDsnEnv(e.target.value)}
            placeholder="Tên biến ENV (vd: EAIS_PROJECT_RO_DSN)"
            className="md:col-span-4 rounded-control border border-line bg-surface px-2.5 py-1.5 font-mono"
          />
        )}
        <input
          type="text"
          value={tablesText}
          onChange={(e) => setTablesText(e.target.value)}
          placeholder="allowed_tables (cách nhau dấu phẩy)"
          className={`${connMode === 'env' ? 'md:col-span-4' : 'md:col-span-8'} rounded-control border border-line bg-surface px-2.5 py-1.5 font-mono`}
        />
        <select
          value={writePolicy}
          onChange={(e) => setWritePolicy(e.target.value as 'read_only' | 'templated_with_approval')}
          className="md:col-span-2 rounded-control border border-line bg-surface px-2 py-1.5"
        >
          <option value="read_only">read_only</option>
          <option value="templated_with_approval">templated_with_approval</option>
        </select>
        <button
          type="button"
          disabled={introspect.isPending || (connMode === 'env' && !dsnEnv.trim()) || allowedTables.length === 0}
          onClick={() => introspect.mutate()}
          className="md:col-span-2 rounded-control bg-slate-900 px-3 py-1.5 text-white font-medium hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
        >
          Introspect DB
        </button>
      </div>

      {schema && (
        <div className="rounded-control border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs text-emerald-900">
          Đã nạp schema ({schema.tables.length} bảng): {schema.tables.map((t) => `${t.name}(${t.columns.length})`).join(', ')}
        </div>
      )}

      <div className="border-t border-line pt-3 space-y-2 text-xs">
        <div className="flex flex-wrap items-center gap-3">
          <input
            type="text"
            value={sessionId}
            onChange={(e) => setSessionId(e.target.value)}
            placeholder="session_id"
            className="w-44 rounded-control border border-line bg-surface px-2.5 py-1 font-mono"
          />
          <label className="inline-flex items-center gap-1.5 cursor-pointer">
            <input type="checkbox" checked={requireConfirm} onChange={(e) => setRequireConfirm(e.target.checked)} />
            Xác nhận cột/SQL trước khi chạy
          </label>
          <label className="inline-flex items-center gap-1.5 cursor-pointer">
            <input type="checkbox" checked={dryRun} onChange={(e) => setDryRun(e.target.checked)} />
            Dry-run (không chạm DB)
          </label>
          <span className="text-slate-500">Templates đã nạp: {templatesQuery.data?.items.length ?? 0}</span>
        </div>

        <div className="flex flex-col sm:flex-row gap-2">
          <input
            type="text"
            value={question}
            onChange={(e) => setQuestion(e.target.value)}
            placeholder="Nhập câu hỏi tiếng Việt để kiểm tra luồng Multi-Step..."
            className="flex-1 rounded-control border border-line bg-surface px-2.5 py-1.5"
          />
          <button
            type="button"
            disabled={plan.isPending || !question.trim()}
            onClick={() => plan.mutate({})}
            className="inline-flex items-center gap-1.5 rounded-control bg-slate-900 px-3 py-1.5 text-white font-medium hover:bg-slate-800 disabled:opacity-50 cursor-pointer shrink-0"
          >
            <Play className="h-3.5 w-3.5" />
            Hỏi thử Runtime
          </button>
        </div>
      </div>

      {errMsg && (
        <div className="rounded-control border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800 flex items-center gap-2">
          <ShieldAlert className="h-4 w-4 shrink-0" />
          <span>{errMsg}</span>
        </div>
      )}

      {planResp && (
        <div className="rounded-control border border-line bg-slate-50 p-3 text-xs space-y-2">
          <div className="flex items-center justify-between">
            <span className="font-semibold">Trạng thái: {planResp.status}</span>
            {planResp.status === 'needs_confirmation' && (
              <button
                type="button"
                onClick={() => plan.mutate({ confirm: true })}
                className="inline-flex items-center gap-1 rounded bg-emerald-700 px-2.5 py-1 text-white font-medium cursor-pointer"
              >
                <CheckCircle2 className="h-3.5 w-3.5" />
                Xác nhận & Chạy
              </button>
            )}
          </div>
          {planResp.clarifications?.map((c) => (
            <div key={c.slot} className="space-y-1">
              <div className="font-medium text-amber-900">{c.question}</div>
              {c.options && (
                <div className="flex flex-wrap gap-1.5">
                  {c.options.map((opt) => (
                    <button
                      key={opt}
                      type="button"
                      onClick={() => plan.mutate({ time_text: opt })}
                      className="rounded border border-amber-300 bg-amber-50 px-2 py-0.5 text-[11px] hover:bg-amber-100 cursor-pointer"
                    >
                      {opt}
                    </button>
                  ))}
                </div>
              )}
            </div>
          ))}
          {planResp.human_logic && <div className="text-slate-700">{planResp.human_logic}</div>}
          {planResp.diagnostic && (
            <div className="text-[11px] text-slate-500 font-mono">
              Diagnostic: bảng=[{planResp.diagnostic.selected_tables?.join(', ')}] · rules={planResp.diagnostic.applied_rules_count} · attempts={planResp.diagnostic.attempts}
              {planResp.diagnostic.matched_template_id ? ` · gợi ý template=${planResp.diagnostic.matched_template_id}` : ''}
            </div>
          )}
          {planResp.summary_text && <div className="font-semibold text-emerald-900">{planResp.summary_text}</div>}
          {planResp.sql && <pre className="overflow-x-auto rounded bg-white border border-line p-2 font-mono text-[11px]">{planResp.sql}</pre>}
          {planResp.sql && (
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={promoteTemplate.isPending}
                onClick={() => promoteTemplate.mutate()}
                className="inline-flex items-center gap-1 rounded border border-line bg-white px-2.5 py-1 text-[11px] font-medium text-ink hover:bg-slate-100 cursor-pointer"
              >
                <BookmarkPlus className="h-3.5 w-3.5" />
                Lưu thành Template chuẩn
              </button>
              {promotedId && <span className="text-[11px] text-emerald-700 font-medium">Đã lưu: {promotedId}</span>}
            </div>
          )}
        </div>
      )}
    </section>
  )
}
