import { useQuery } from '@tanstack/react-query'
import { ArrowLeft, ArrowRight, Cpu, Save, Shield } from 'lucide-react'
import { getRuntimeModels } from '../api/documents'
import type { ClientConfig } from '../api/http'
import type { AgentHarnessConfig, AgentRow } from '../api/types'
import { BOT_DOMAIN_PRESETS } from '../config/botPresets'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'

const INPUT_CLS =
  'w-full rounded-control border border-line bg-surface-muted px-3 py-2 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none'

const CRUD_OPTIONS: { code: string; label: string }[] = [
  { code: 'read', label: 'Đọc' },
  { code: 'create', label: 'Thêm' },
  { code: 'update', label: 'Sửa' },
  { code: 'delete', label: 'Xóa' },
  { code: 'export', label: 'Xuất' },
]

interface AgentStepHarnessProps {
  cfg: ClientConfig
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

  const modelsQuery = useQuery({
    queryKey: ['runtime-models', p.cfg.baseUrl, p.cfg.tenantHint],
    queryFn: () => getRuntimeModels(p.cfg),
    staleTime: 60_000,
  })
  const m = modelsQuery.data

  return (
    <div className="space-y-4 rounded-card border border-line bg-surface p-4 sm:p-5">
      {/* System Runtime Models — Read-Only View */}
      <div className="rounded-control border border-line bg-surface-muted/50 p-3.5 space-y-2.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Cpu className="w-4 h-4 text-accent" />
            <span className="text-xs font-semibold text-ink">Cấu hình Model Hệ Thống (Runtime ENV — Chỉ xem)</span>
          </div>
          <StatusBadge tone="info">Mặc định toàn hệ thống</StatusBadge>
        </div>
        {m ? (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2.5 text-xs">
            <div className="rounded-control border border-line bg-surface px-3 py-2">
              <div className="text-[11px] text-ink-subtle">LLM Trả lời chính</div>
              <div className="font-mono font-medium text-ink truncate mt-0.5">{m.answer_model || 'Chưa cấu hình'}</div>
              <div className="text-[11px] text-ink-subtle mt-0.5">
                max_tokens: {m.answer_max_tokens || 'auto'} · reasoning: {m.answer_reasoning_effort || 'default'}
              </div>
            </div>
            <div className="rounded-control border border-line bg-surface px-3 py-2">
              <div className="text-[11px] text-ink-subtle">LLM Dự phòng (Fallback)</div>
              <div className="font-mono font-medium text-ink truncate mt-0.5">{m.answer_fallback_model || 'Không bật'}</div>
              <div className="text-[11px] text-ink-subtle mt-0.5">
                Tự chuyển khi model chính lỗi / 429
              </div>
            </div>
            <div className="rounded-control border border-line bg-surface px-3 py-2">
              <div className="text-[11px] text-ink-subtle">Chế độ tri thức</div>
              <div className="font-mono font-medium text-ok truncate mt-0.5">Full Payload Caching (CAG)</div>
              <div className="text-[11px] text-ink-subtle mt-0.5">
                0 ms truy hồi · Không cắt chunk · Không Vector/Rerank
              </div>
            </div>
            <div className="rounded-control border border-line bg-surface px-3 py-2">
              <div className="text-[11px] text-ink-subtle">Vision (Đọc ảnh)</div>
              <div className="font-mono font-medium text-ink truncate mt-0.5">
                {m.vision_provider ? (m.vision_model || m.vision_provider) : 'Đang tắt'}
              </div>
              <div className="text-[11px] text-ink-subtle mt-0.5">
                Bộ nhớ hội thoại: Asymmetric Room Context (Epoch)
              </div>
            </div>
          </div>
        ) : (
          <p className="text-xs text-ink-subtle">Đang tải thông số model hệ thống...</p>
        )}
      </div>

      {/* 1-Click Domain Profile Presets */}
      {!isDBBot && p.canManage && (
        <div className="rounded-control border border-line bg-surface-muted/40 p-3 space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-xs font-semibold text-ink">Áp dụng nhanh Hồ sơ Lĩnh vực (Domain Preset — 1 Click)</span>
            <span className="text-[11px] text-ink-subtle">Tự điền chế độ kiểm chứng, PII &amp; câu chuyển nhân viên phù hợp</span>
          </div>
          <div className="flex flex-wrap gap-2">
            {BOT_DOMAIN_PRESETS.filter((pr) => pr.agentType === p.agent.agent_type).map((pr) => (
              <Button
                key={pr.id}
                variant="secondary"
                size="sm"
                onClick={() => p.onChangeHarness({ ...p.editHarness, ...pr.harnessPatch })}
                title={pr.badges.join(' · ')}
              >
                {pr.title}
              </Button>
            ))}
          </div>
        </div>
      )}

      {/* Status + Verification Mode + PII + Refusal Messages */}
      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-3 pt-1">
        <label className="space-y-1 text-xs text-ink-muted">
          <span className="font-medium text-ink">Trạng thái Bot</span>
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
        <label className="space-y-1 text-xs text-ink-muted">
          <span className="font-medium text-ink">Chế độ che PII (SĐT / CCCD)</span>
          <select
            className={INPUT_CLS}
            value={p.editHarness.pii_mask_mode || 'off'}
            disabled={!p.canManage}
            onChange={(e) =>
              p.onChangeHarness({
                ...p.editHarness,
                pii_mask_mode: e.target.value as AgentHarnessConfig['pii_mask_mode'],
              })
            }
          >
            <option value="off">Không che — Hiển thị nguyên bản (Mặc định)</option>
            <option value="partial">Che 1 nửa khi đọc (035****280)</option>
            <option value="full">Che toàn bộ khi đọc ([REDACTED])</option>
          </select>
        </label>
        <label className="space-y-1 text-xs text-ink-muted">
          <span className="font-medium text-ink">Câu từ chối ngoài phạm vi (OUT_OF_SCOPE)</span>
          <input
            className={INPUT_CLS}
            placeholder="Mặc định: Câu hỏi này nằm ngoài phạm vi..."
            value={p.editHarness.out_of_scope_message ?? ''}
            disabled={!p.canManage}
            onChange={(e) => p.onChangeHarness({ ...p.editHarness, out_of_scope_message: e.target.value })}
          />
        </label>
        <label className="space-y-1 text-xs text-ink-muted">
          <span className="font-medium text-ink">Câu từ chối khi thiếu dữ liệu (NO_KNOWLEDGE)</span>
          <input
            className={INPUT_CLS}
            placeholder="Mặc định: Chưa có tài liệu trả lời được..."
            value={p.editHarness.no_knowledge_message ?? ''}
            disabled={!p.canManage}
            onChange={(e) => p.onChangeHarness({ ...p.editHarness, no_knowledge_message: e.target.value })}
          />
        </label>
        <label className="space-y-1 text-xs text-ink-muted">
          <span className="font-medium text-ink">Chế độ kiểm chứng đầu ra</span>
          <select
            className={INPUT_CLS}
            value={p.editHarness.verification_mode || 'strict_audit'}
            disabled={!p.canManage}
            onChange={(e) =>
              p.onChangeHarness({
                ...p.editHarness,
                verification_mode: e.target.value as AgentHarnessConfig['verification_mode'],
              })
            }
          >
            <option value="strict_audit">Kiểm toán chặt (Pháp chế / Tài chính)</option>
            <option value="commercial_grounded">Thương mại tự nhiên (Bán hàng / CSKH)</option>
          </select>
        </label>
        <label className="flex items-center gap-2 text-xs text-ink pt-5 cursor-pointer">
          <input
            type="checkbox"
            checked={Boolean(p.editHarness.no_cjk_leak)}
            disabled={!p.canManage}
            onChange={(e) => p.onChangeHarness({ ...p.editHarness, no_cjk_leak: e.target.checked })}
          />
          <span>Tự động chặn ký tự ngoại lai (CJK)</span>
        </label>
      </div>

      {/* DB Analyst-only Controls (Hidden for rag_chatbot) */}
      {isDBBot && (
        <div className="space-y-4 pt-3 border-t border-line">
          <div className="space-y-1.5">
            <p className="text-xs font-medium text-ink">Quyền CRUD của Bot Database (khóa trần theo quyền hiện tại của bạn)</p>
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
                    className={`px-3 py-1.5 rounded-control text-xs border transition-colors cursor-pointer ${
                      active ? 'bg-accent-soft text-accent border-accent/30 font-medium' : 'bg-surface-muted text-ink-muted border-line'
                    } ${!allowed ? 'opacity-40 cursor-not-allowed' : ''}`}
                  >
                    {opt.label}
                  </button>
                )
              })}
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-4 gap-3">
            <label className="space-y-1 text-xs text-ink-muted">
              <span>Engine CSDL (Plugin c8)</span>
              <select
                className={INPUT_CLS}
                value={p.editHarness.engine ?? ''}
                disabled={!p.canManage}
                onChange={(e) =>
                  p.onChangeHarness({ ...p.editHarness, engine: e.target.value as AgentHarnessConfig['engine'] })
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
                  p.onChangeHarness({ ...p.editHarness, schema_mode: e.target.value as AgentHarnessConfig['schema_mode'] })
                }
              >
                <option value="physical">Bảng vật lý (information_schema)</option>
                <option value="generic_metadata">CRM Generic / Seed (JSONB / EAV)</option>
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
              <span>Trần ký tự Prompt</span>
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

          <label className="block space-y-1 text-xs text-ink-muted">
            <span>Hướng dẫn gọi Tool / SQL (Tool Guidance c4 — mỗi dòng 1 quy tắc)</span>
            <textarea
              className={`${INPUT_CLS} min-h-[84px] resize-y font-mono`}
              placeholder="Ví dụ: Luôn lọc deleted_at IS NULL và dùng Template duyệt sẵn trước khi sinh truy vấn mới"
              value={(p.editHarness.tool_guidance ?? []).join('\n')}
              disabled={!p.canManage}
              onChange={(e) => p.onChangeHarness({ ...p.editHarness, tool_guidance: parseLines(e.target.value) })}
            />
          </label>
        </div>
      )}

      {/* Collapsible Advanced Memory c3 */}
      <details className="rounded-control border border-line bg-surface-muted/40 px-3.5 py-2.5">
        <summary className="text-xs font-medium text-ink-muted cursor-pointer select-none">
          Cấu hình nâng cao — Bộ nhớ Workspace đã kiểm chứng (Memory c3, tùy chọn)
        </summary>
        <div className="mt-2.5 space-y-1.5">
          <p className="text-[11px] text-ink-subtle">
            Chỉ dùng khi cần ghim vài sự thật cố định ngoài tài liệu (vd: địa chỉ cơ sở, giờ làm việc, quy ước nội bộ). Mỗi dòng 1 sự thật ngắn.
          </p>
          <textarea
            className={`${INPUT_CLS} min-h-[84px] resize-y`}
            placeholder="Ví dụ: Cơ sở 1 tại 123 Nguyễn Huệ, mở cửa 09:00 - 20:00 hàng ngày."
            value={(p.editHarness.workspace_facts ?? []).join('\n')}
            disabled={!p.canManage}
            onChange={(e) => p.onChangeHarness({ ...p.editHarness, workspace_facts: parseLines(e.target.value) })}
          />
        </div>
      </details>

      <div className="flex flex-wrap items-center justify-between gap-2 pt-3 border-t border-line">
        <Button variant="ghost" onClick={p.onPrevStep}>
          <ArrowLeft className="w-3.5 h-3.5" />
          Quay lại Bước 2
        </Button>
        <div className="flex flex-wrap items-center gap-2">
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
          <Button variant="primary" onClick={p.onNextStep}>
            Bước 4 (Test Bot)
            <ArrowRight className="w-3.5 h-3.5" />
          </Button>
        </div>
      </div>
    </div>
  )
}
