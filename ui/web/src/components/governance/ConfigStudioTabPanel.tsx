import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { GitCompare } from 'lucide-react'
import { useState } from 'react'
import {
  ApiError,
  type ConfigLintResponse,
  deleteConfigDraft,
  getConfigDiff,
  getConfigDraft,
  getTenantConfig,
  postConfigLint,
  postPublishConfigDraft,
  putConfigDraft,
  putTenantConfig,
} from '../../api/client'
import { useSessionStore } from '../../store/session'
import { ByokKeysCard } from '../ByokKeysCard'
import { ConfigVersionHistory } from '../ConfigVersionHistory'
import { SplitTestChat } from '../SplitTestChat'
import { StatusBadge } from '../StatusBadge'
import { TenantConfigEditor } from '../TenantConfigEditor'
import { ConfigDiffDrawer } from '../ui/ConfigDiffDrawer'
import { RetrievalAndPresetCard } from './RetrievalAndPresetCard'

export function ConfigStudioTabPanel({ onError }: { onError: (msg: string | null) => void }) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const qc = useQueryClient()

  const [configDraft, setConfigDraft] = useState<string | null>(null)
  const [configNotice, setConfigNotice] = useState<string | null>(null)
  const [diffOpen, setDiffOpen] = useState(false)
  const [lintResult, setLintResult] = useState<ConfigLintResponse | null>(null)

  const configQuery = useQuery({
    queryKey: ['tenant-config', baseUrl, token, tenantHint],
    queryFn: () => getTenantConfig(cfg),
    enabled: Boolean(token.trim()),
  })

  const draftQuery = useQuery({
    queryKey: ['config-draft', baseUrl, token, tenantHint],
    queryFn: () => getConfigDraft(cfg),
    enabled: Boolean(token.trim()),
  })

  const diffQuery = useQuery({
    queryKey: ['config-diff', baseUrl, token, tenantHint],
    queryFn: () => getConfigDiff(cfg, 'live', 'draft'),
    enabled: diffOpen && Boolean(draftQuery.data?.has_draft),
  })

  const parseCurrent = (): Record<string, unknown> => {
    const raw = configDraft ?? JSON.stringify(configQuery.data?.bundle ?? {}, null, 2)
    return JSON.parse(raw) as Record<string, unknown>
  }

  const saveConfigMutation = useMutation({
    mutationFn: () => putTenantConfig(cfg, parseCurrent()),
    onSuccess: (res) => {
      onError(null)
      setConfigDraft(JSON.stringify(res.bundle, null, 2))
      setConfigNotice(
        res.changed
          ? `Đã lưu phiên bản v${res.version} và áp dụng nóng cho tổ chức ${res.tenant_id}.`
          : `Cấu hình không đổi (vẫn ở phiên bản v${res.version}).`,
      )
      void qc.invalidateQueries({ queryKey: ['tenant-config'] })
      void qc.invalidateQueries({ queryKey: ['config-versions'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
    onError: (err) => {
      onError(err instanceof ApiError ? err.message : 'JSON cấu hình không hợp lệ hoặc bị từ chối')
    },
  })

  const saveDraftMutation = useMutation({
    mutationFn: () => putConfigDraft(cfg, parseCurrent()),
    onSuccess: (res) => {
      onError(null)
      setLintResult(null)
      setConfigNotice(
        `Đã lưu bản nháp dựa trên v${res.base_version}. Bật "Use draft" ở khung chat bên phải để test thử trước khi Xuất bản.`,
      )
      void qc.invalidateQueries({ queryKey: ['config-draft'] })
    },
    onError: (err) => {
      onError(err instanceof ApiError ? err.message : 'Lưu bản nháp thất bại')
    },
  })

  const publishDraftMutation = useMutation({
    mutationFn: () => postPublishConfigDraft(cfg),
    onSuccess: (res) => {
      onError(null)
      setLintResult(null)
      setConfigDraft(null)
      setConfigNotice(`Đã xuất bản bản nháp lên phiên bản chính thức v${res.version} và áp dụng nóng!`)
      void qc.invalidateQueries({ queryKey: ['tenant-config'] })
      void qc.invalidateQueries({ queryKey: ['config-versions'] })
      void qc.invalidateQueries({ queryKey: ['config-draft'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
    onError: (err) => {
      onError(err instanceof ApiError ? err.message : 'Xuất bản bản nháp thất bại')
    },
  })

  const discardDraftMutation = useMutation({
    mutationFn: () => deleteConfigDraft(cfg),
    onSuccess: () => {
      onError(null)
      setConfigNotice('Đã hủy bản nháp cấu hình.')
      void qc.invalidateQueries({ queryKey: ['config-draft'] })
    },
  })

  const lintMutation = useMutation({
    mutationFn: () => postConfigLint(cfg, parseCurrent()),
    onSuccess: (res) => {
      onError(null)
      setLintResult(res)
    },
    onError: (err) => {
      onError(err instanceof ApiError ? err.message : 'Kiểm định cấu hình thất bại')
    },
  })

  return (
    <div className="grid grid-cols-1 xl:grid-cols-[minmax(0,1fr)_400px] gap-4 items-start">
      <div className="space-y-4">
        <div className="rounded-card border border-line bg-surface p-5 shadow-card space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-ink">
                Cấu hình Bot &amp; Kiểm định Vệ sinh (DB-First Hot Reload)
              </h2>
              <p className="text-xs text-ink-subtle mt-0.5">
                Mọi thay đổi được kiểm định bí mật 0% LLM trước khi lưu vào PostgreSQL.
              </p>
            </div>
            {configQuery.data && (
              <div className="flex flex-wrap items-center gap-2">
                <StatusBadge tone="info">v{configQuery.data.version}</StatusBadge>
                <StatusBadge tone="neutral">{configQuery.data.source}</StatusBadge>
                {draftQuery.data?.draft_stale && (
                  <StatusBadge tone="warning">
                    Nháp cũ (dựa trên v{draftQuery.data.draft?.base_version})
                  </StatusBadge>
                )}
              </div>
            )}
          </div>

          {configNotice && (
            <div className="rounded-control border border-emerald-200 bg-emerald-50 p-3 text-xs text-emerald-800">
              {configNotice}
            </div>
          )}

          {lintResult && (
            <div
              className={`rounded-control border p-3 text-xs space-y-1.5 ${
                lintResult.has_errors
                  ? 'border-rose-200 bg-rose-50 text-rose-800'
                  : lintResult.findings.length > 0
                    ? 'border-amber-200 bg-amber-50 text-amber-800'
                    : 'border-emerald-200 bg-emerald-50 text-emerald-800'
              }`}
            >
              <div className="font-medium">
                {lintResult.has_errors
                  ? `Phát hiện ${lintResult.findings.length} vấn đề bảo mật/vệ sinh (0% LLM lint)`
                  : lintResult.findings.length > 0
                    ? `Có ${lintResult.findings.length} cảnh báo vệ sinh cấu hình`
                    : 'Đạt kiểm định vệ sinh & bảo mật (0 cảnh báo)'}
              </div>
              {lintResult.findings.map((f, idx) => (
                <div key={`${f.code}-${idx}`} className="font-mono text-[11px]">
                  [{f.severity.toUpperCase()}] {f.field}: {f.message}
                  {f.masked ? ` (${f.masked})` : ''}
                </div>
              ))}
            </div>
          )}

          {configQuery.isLoading ? (
            <div className="text-sm text-ink-subtle">Đang tải cấu hình từ cơ sở dữ liệu...</div>
          ) : configQuery.data ? (
            <>
              <TenantConfigEditor
                rawJson={configDraft ?? JSON.stringify(configQuery.data.bundle, null, 2)}
                fallbackBundle={configQuery.data.bundle}
                onChangeRawJson={(next) => {
                  setConfigNotice(null)
                  setConfigDraft(next)
                }}
              />
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    onClick={() => {
                      setConfigDraft(null)
                      setConfigNotice(null)
                      void configQuery.refetch()
                    }}
                    className="rounded-control border border-line px-3 py-1.5 text-xs font-medium text-ink-muted hover:bg-surface-muted cursor-pointer"
                  >
                    Khôi phục bản hiện tại
                  </button>
                  <button
                    type="button"
                    onClick={() => lintMutation.mutate()}
                    disabled={lintMutation.isPending}
                    className="rounded-control border border-line px-3 py-1.5 text-xs font-medium text-ink-muted hover:bg-surface-muted disabled:opacity-50 cursor-pointer"
                  >
                    {lintMutation.isPending ? 'Đang quét...' : 'Kiểm định nhanh (Lint)'}
                  </button>
                  <button
                    type="button"
                    onClick={() => saveDraftMutation.mutate()}
                    disabled={saveDraftMutation.isPending}
                    className="rounded-control border border-amber-300 bg-amber-50 px-3 py-1.5 text-xs font-medium text-amber-800 hover:bg-amber-100 disabled:opacity-50 cursor-pointer"
                  >
                    {saveDraftMutation.isPending ? 'Đang lưu nháp...' : 'Lưu nháp (Draft)'}
                  </button>
                  {draftQuery.data?.has_draft && (
                    <>
                      <button
                        type="button"
                        onClick={() => setDiffOpen(true)}
                        className="inline-flex items-center gap-1.5 rounded-control border border-sky-200 bg-sky-50 px-3 py-1.5 text-xs font-medium text-sky-800 hover:bg-sky-100 cursor-pointer"
                      >
                        <GitCompare className="h-3.5 w-3.5" />
                        So sánh ({draftQuery.data.diff_count ?? 0})
                      </button>
                      <button
                        type="button"
                        onClick={() => publishDraftMutation.mutate()}
                        disabled={publishDraftMutation.isPending}
                        className="rounded-control bg-emerald-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-50 cursor-pointer"
                      >
                        Xuất bản nháp
                      </button>
                      <button
                        type="button"
                        onClick={() => discardDraftMutation.mutate()}
                        disabled={discardDraftMutation.isPending}
                        className="rounded-control border border-rose-200 px-2.5 py-1.5 text-xs text-rose-700 hover:bg-rose-50 cursor-pointer"
                      >
                        Hủy nháp
                      </button>
                    </>
                  )}
                </div>
                <button
                  type="button"
                  onClick={() => saveConfigMutation.mutate()}
                  disabled={saveConfigMutation.isPending}
                  className="rounded-control bg-slate-900 px-4 py-2 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
                >
                  {saveConfigMutation.isPending ? 'Đang kiểm định & lưu...' : 'Lưu & áp dụng ngay'}
                </button>
              </div>
            </>
          ) : null}
        </div>
        <RetrievalAndPresetCard
          bundleJson={configDraft ?? JSON.stringify(configQuery.data?.bundle ?? {}, null, 2)}
          onChangeBundle={(next) => setConfigDraft(next)}
        />
        <ConfigVersionHistory
          currentVersion={configQuery.data?.version}
          onRolledBack={(newVer) => {
            setConfigDraft(null)
            setConfigNotice(`Đã khôi phục (rollback) và áp dụng nóng thành phiên bản v${newVer}.`)
          }}
        />
        <ByokKeysCard />
      </div>
      <SplitTestChat
        hasDraft={Boolean(draftQuery.data?.has_draft)}
        renderMedia={
          (configQuery.data?.bundle?.extra as Record<string, unknown> | undefined)?.render_media !==
          false
        }
      />
      <ConfigDiffDrawer
        open={diffOpen}
        onClose={() => setDiffOpen(false)}
        fromLabel={diffQuery.data?.from}
        toLabel={diffQuery.data?.to}
        diffs={diffQuery.data?.diffs ?? []}
        isLoading={diffQuery.isLoading}
        error={
          diffQuery.isError
            ? diffQuery.error instanceof ApiError
              ? diffQuery.error.message
              : 'Không thể tải diff'
            : null
        }
        onRetry={() => void diffQuery.refetch()}
      />
    </div>
  )
}
