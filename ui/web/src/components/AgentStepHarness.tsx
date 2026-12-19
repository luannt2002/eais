import { ArrowLeft, ArrowRight, Save, Shield } from 'lucide-react'
import type { AgentHarnessConfig, AgentRow } from '../api/types'
import { Button } from './ui/Button'

const INPUT_CLS =
  'w-full rounded-control border border-line bg-surface-muted px-3 py-1.5 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none'

const CRUD_OPTIONS: { code: string; label: string }[] = [
  { code: 'read', label: 'Đọc' },
  { code: 'create', label: 'Thêm' },
  { code: 'update', label: 'Sửa' },
  { code: 'delete', label: 'Xóa' },
  { code: 'export', label: 'Xuất' },
]

interface AgentStepHarnessProps {
  agent: AgentRow
  canManage: boolean
  isPending: boolean
  callerCRUD: Set<string>
  editCRUD: string[]
  editStatus: AgentRow['status']
  editHarness: AgentHarnessConfig
  onToggleCRUD: (code: string) => void
  onChangeStatus: (status: AgentRow['status']) => void
  onChangeHarness: (cfg: AgentHarnessConfig) => void
  onSave: (overrideStatus?: AgentRow['status']) => void
  onPrevStep: () => void
  onNextStep: () => void
}

const parseLines = (raw: string): string[] =>
  raw
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line.length > 0)

export function AgentStepHarness(p: AgentStepHarnessProps) {
  const isDBBot = p.agent.agent_type === 'db_analyst'
  return (
    <div className="space-y-4 rounded-card border border-line bg-surface p-4">
      <div className="space-y-1.5">
        <p className="text-xs text-ink-muted">Quyền CRUD của Bot (khóa trần theo quyền hiện tại của bạn trong Workspace)</p>
        <div className="flex flex-wrap gap-1.5">
          {CRUD_OPTIONS.map((opt) => {
            const allowed = p.callerCRUD.has(opt.code)
            const active = p.editCRUD.includes(opt.code)
            return (
              <button
                key={opt.code}
                type="button"
                disabled={!allowed || !p.canManage}
                onClick={() => p.onToggleCRUD(opt.code)}
                className={`px-2.5 py-1.5 rounded-control text-xs border transition-colors ${
                  active ? 'bg-accent-soft text-accent border-accent/30 font-medium' : 'bg-surface-muted text-ink-muted border-line'
                } ${!allowed ? 'opacity-40 cursor-not-allowed' : ''}`}
              >
                {opt.label}
              </button>
            )
          })}
        </div>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
        <label className="space-y-1 text-xs text-ink-muted">
          <span>Tầng Model</span>
          <select
            className={INPUT_CLS}
            value={p.editHarness.model_tier}
            disabled={!p.canManage}
            onChange={(e) => p.onChangeHarness({ ...p.editHarness, model_tier: e.target.value as AgentHarnessConfig['model_tier'] })}
          >
            <option value="auto">Tự động (Fast → Strong)</option>
            <option value="fast">Nhanh (Tiết kiệm)</option>
            <option value="strong">Mạnh (Phân tích sâu)</option>
          </select>
        </label>
        <label className="space-y-1 text-xs text-ink-muted">
          <span>Giới hạn số dòng (max_rows)</span>
          <input
            className={INPUT_CLS}
            type="number"
            min={1}
            max={5000}
            value={p.editHarness.max_rows > 0 ? String(p.editHarness.max_rows) : ''}
            disabled={!p.canManage}
            onChange={(e) => {
              const parsed = Number(e.target.value)
              p.onChangeHarness({ ...p.editHarness, max_rows: Number.isFinite(parsed) && parsed > 0 ? Math.trunc(parsed) : 0 })
            }}
          />
        </label>
        <label className="space-y-1 text-xs text-ink-muted">
          <span>Trạng thái Bot</span>
          <select
            className={INPUT_CLS}
            value={p.editStatus}
            disabled={!p.canManage}
            onChange={(e) => p.onChangeStatus(e.target.value as AgentRow['status'])}
          >
            <option value="draft">Nháp (draft)</option>
            <option value="active">Đang hoạt động (active)</option>
            <option value="paused">Tạm dừng (paused)</option>
            <option value="archived">Lưu trữ (archived)</option>
          </select>
        </label>
      </div>

      {isDBBot && (
        <div className="grid grid-cols-1 md:grid-cols-3 gap-3 pt-2 border-t border-line">
          <label className="space-y-1 text-xs text-ink-muted">
            <span>Engine CSDL (Plugin c8)</span>
            <select
              className={INPUT_CLS}
              value={p.editHarness.engine ?? ''}
              disabled={!p.canManage}
              onChange={(e) =>
                p.onChangeHarness({
                  ...p.editHarness,
                  engine: e.target.value as AgentHarnessConfig['engine'],
                })
              }
            >
              <option value="">Chọn engine CSDL...</option>
              <option value="postgres">PostgreSQL (SQL AST)</option>
              <option value="mysql">MySQL (SQL AST)</option>
              <option value="mongodb">MongoDB (Aggregation Pipeline)</option>
            </select>
          </label>
          <label className="space-y-1 text-xs text-ink-muted">
            <span>Chế độ Schema</span>
            <select
              className={INPUT_CLS}
              value={p.editHarness.schema_mode ?? 'physical'}
              disabled={!p.canManage}
              onChange={(e) =>
                p.onChangeHarness({
                  ...p.editHarness,
                  schema_mode: e.target.value as AgentHarnessConfig['schema_mode'],
                })
              }
            >
              <option value="physical">Bảng vật lý (information_schema)</option>
              <option value="generic_metadata">CRM Generic / Seed (JSONB / EAV)</option>
            </select>
          </label>
          <label className="space-y-1 text-xs text-ink-muted">
            <span>Trần ký tự Prompt (max_prompt_chars)</span>
            <input
              className={INPUT_CLS}
              type="number"
              min={2000}
              max={24000}
              value={p.editHarness.max_prompt_chars ? String(p.editHarness.max_prompt_chars) : '12000'}
              disabled={!p.canManage}
              onChange={(e) => {
                const parsed = Number(e.target.value)
                p.onChangeHarness({
                  ...p.editHarness,
                  max_prompt_chars: Number.isFinite(parsed) && parsed > 0 ? Math.trunc(parsed) : 12000,
                })
              }}
            />
          </label>
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-2 gap-3 pt-2 border-t border-line">
        <label className="space-y-1 text-xs text-ink-muted">
          <span>Bộ nhớ Workspace đã kiểm chứng (Memory c3 — mỗi dòng 1 sự thật)</span>
          <textarea
            className={`${INPUT_CLS} min-h-[76px] resize-y`}
            placeholder="Ví dụ: Trong workspace này, hợp đồng chốt có stage='won' trên crm_records (module_code='deals')"
            value={(p.editHarness.workspace_facts ?? []).join('\n')}
            disabled={!p.canManage}
            onChange={(e) => p.onChangeHarness({ ...p.editHarness, workspace_facts: parseLines(e.target.value) })}
          />
        </label>
        <label className="space-y-1 text-xs text-ink-muted">
          <span>Hướng dẫn gọi Tool (Tool Guidance c4 — mỗi dòng 1 quy tắc)</span>
          <textarea
            className={`${INPUT_CLS} min-h-[76px] resize-y`}
            placeholder="Ví dụ: Luôn lọc deleted_at IS NULL và dùng Template duyệt sẵn trước khi sinh truy vấn mới"
            value={(p.editHarness.tool_guidance ?? []).join('\n')}
            disabled={!p.canManage}
            onChange={(e) => p.onChangeHarness({ ...p.editHarness, tool_guidance: parseLines(e.target.value) })}
          />
        </label>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-line">
        <Button variant="ghost" onClick={p.onPrevStep}>
          <ArrowLeft className="w-3.5 h-3.5" />
          Quay lại Bước 2
        </Button>
        <div className="flex items-center gap-2">
          {p.canManage && (
            <Button variant="secondary" disabled={p.isPending} onClick={() => p.onSave(undefined)}>
              <Save className="w-3.5 h-3.5" />
              Lưu Harness
            </Button>
          )}
          {p.canManage && p.agent.status !== 'active' && (
            <Button variant="primary" disabled={p.isPending} onClick={() => p.onSave('active')}>
              <Shield className="w-3.5 h-3.5" />
              Kích hoạt Bot (Readiness Gate)
            </Button>
          )}
          <Button variant="secondary" onClick={p.onNextStep}>
            Bước 4 (API Key)
            <ArrowRight className="w-3.5 h-3.5" />
          </Button>
        </div>
      </div>
    </div>
  )
}
