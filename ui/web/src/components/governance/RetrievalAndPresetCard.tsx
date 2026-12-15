import { Sliders, Sparkles } from 'lucide-react'

interface IndustryPreset {
  id: string
  label: string
  instructions: string
  temperature: number
  dlpProfile: string
  minCover: number
}

const INDUSTRY_PRESETS: IndustryPreset[] = [
  {
    id: 'commerce',
    label: 'CSKH Thương mại',
    instructions:
      'Bạn là trợ lý tư vấn sản phẩm và chính sách bán hàng. Chỉ trả lời dựa trên bảng giá và tài liệu chính thức được cung cấp; tuyệt đối không tự bịa khuyến mãi hoặc cam kết ngoài tài liệu.',
    temperature: 0.2,
    dlpProfile: 'vn_standard',
    minCover: 0.35,
  },
  {
    id: 'hr',
    label: 'Nội bộ HR & Quy chế',
    instructions:
      'Bạn là trợ lý tra cứu quy chế nhân sự nội bộ. Luôn trích dẫn rõ điều khoản/mục trong tài liệu; nếu câu hỏi vượt thẩm quyền hoặc thiếu căn cứ, hướng dẫn nhân viên liên hệ phòng Nhân sự.',
    temperature: 0.1,
    dlpProfile: 'strict',
    minCover: 0.45,
  },
  {
    id: 'finance',
    label: 'Kế toán & Đối soát',
    instructions:
      'Bạn là trợ lý đối chiếu số liệu tài chính. Tuyệt đối không tự ước lượng hay làm tròn số liệu ngoài nguồn chuẩn; mọi con số phải có mã chứng từ đối chiếu rõ ràng.',
    temperature: 0.0,
    dlpProfile: 'strict',
    minCover: 0.55,
  },
  {
    id: 'b2b',
    label: 'Tư vấn B2B & SLA',
    instructions:
      'Bạn là trợ lý hỗ trợ khách hàng doanh nghiệp. Trả lời ngắn gọn, đúng SLA và tài liệu kỹ thuật đã phát hành; không tiết lộ thông tin nội bộ hoặc khách hàng khác.',
    temperature: 0.15,
    dlpProfile: 'vn_standard',
    minCover: 0.4,
  },
]

interface Props {
  bundleJson: string
  onChangeBundle: (nextJson: string) => void
}

export function RetrievalAndPresetCard({ bundleJson, onChangeBundle }: Props) {
  let parsed: Record<string, unknown> = {}
  try {
    parsed = JSON.parse(bundleJson || '{}') as Record<string, unknown>
  } catch {
    return null
  }
  const extra = (parsed.extra && typeof parsed.extra === 'object' ? parsed.extra : {}) as Record<string, unknown>
  const ragCfg = (extra.rag && typeof extra.rag === 'object' ? extra.rag : {}) as Record<string, unknown>
  const cragEnabled = Boolean(ragCfg.crag_enabled)
  const strategy = typeof ragCfg.retrieval_strategy === 'string' ? ragCfg.retrieval_strategy : 'rag'

  function patchRag(patch: Record<string, unknown>) {
    const next = {
      ...parsed,
      extra: {
        ...extra,
        rag: { ...ragCfg, ...patch },
      },
    }
    onChangeBundle(JSON.stringify(next, null, 2))
  }

  function applyPreset(p: IndustryPreset) {
    const next = {
      ...parsed,
      instructions: p.instructions,
      temperature: p.temperature,
      dlp_profile: p.dlpProfile,
      knowledge_fallback_min_cover: p.minCover,
    }
    onChangeBundle(JSON.stringify(next, null, 2))
  }

  return (
    <div className="rounded-card border border-line bg-surface p-4 shadow-card space-y-4">
      <div className="space-y-2">
        <div className="flex items-center gap-1.5 text-xs font-semibold text-ink">
          <Sliders className="h-3.5 w-3.5 text-accent" />
          Chiến lược Truy hồi &amp; CRAG theo Tenant (P3.1)
        </div>
        <div className="flex flex-wrap items-center gap-4 text-xs">
          <label className="inline-flex items-center gap-2 cursor-pointer text-ink">
            <input
              type="checkbox"
              checked={cragEnabled}
              onChange={(e) => patchRag({ crag_enabled: e.target.checked })}
              className="rounded border-line"
            />
            Bật CRAG tự viết lại truy vấn yếu (Corrective RAG)
          </label>
          <div className="flex items-center gap-1.5">
            <span className="text-ink-subtle">Chiến lược:</span>
            <select
              value={strategy}
              onChange={(e) => patchRag({ retrieval_strategy: e.target.value })}
              className="rounded-control border border-line bg-surface px-2 py-1 text-xs font-mono text-ink"
            >
              <option value="rag">rag (Hybrid Vector + BM25)</option>
              <option value="auto">auto (Tự chọn Full-Context / RAG)</option>
              <option value="full_context">full_context (Nạp toàn văn kho nhỏ)</option>
            </select>
          </div>
        </div>
      </div>

      <div className="border-t border-line pt-3 space-y-2">
        <div className="flex items-center gap-1.5 text-xs font-semibold text-ink">
          <Sparkles className="h-3.5 w-3.5 text-amber-500" />
          Nạp nhanh Preset chuẩn theo ngành (P3.2 — tự điền vào nháp)
        </div>
        <div className="flex flex-wrap gap-2">
          {INDUSTRY_PRESETS.map((p) => (
            <button
              key={p.id}
              type="button"
              onClick={() => applyPreset(p)}
              className="rounded-control border border-line bg-surface-muted px-2.5 py-1 text-xs text-ink hover:border-accent hover:text-accent cursor-pointer"
            >
              {p.label}
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}
