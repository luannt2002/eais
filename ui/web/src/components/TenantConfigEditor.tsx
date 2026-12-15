import { Code2, SlidersHorizontal } from 'lucide-react'
import { useState } from 'react'
import type { TenantConfigView } from '../api/client'
import { RefusalTemplatesEditor, type RefusalTemplatesMap } from './RefusalTemplatesEditor'
import { SystemPromptStudio } from './SystemPromptStudio'

type Bundle = TenantConfigView['bundle']

function parseBundleWithStatus(raw: string, fallback: Bundle): { bundle: Bundle; parseError: string | null } {
  try {
    const parsed = JSON.parse(raw) as Bundle
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return { bundle: fallback, parseError: 'JSON cấu hình phải là một đối tượng (object).' }
    }
    return { bundle: parsed, parseError: null }
  } catch (err) {
    return {
      bundle: fallback,
      parseError: err instanceof Error ? err.message : 'Cú pháp JSON không hợp lệ',
    }
  }
}

export function TenantConfigEditor({
  rawJson,
  fallbackBundle,
  onChangeRawJson,
}: {
  rawJson: string
  fallbackBundle: Bundle
  onChangeRawJson: (nextJson: string) => void
}) {
  const [mode, setMode] = useState<'visual' | 'json'>('visual')
  const { bundle, parseError } = parseBundleWithStatus(rawJson, fallbackBundle)

  const instructions = bundle.instructions ?? ''
  const temperature = typeof bundle.temperature === 'number' ? bundle.temperature : 0.1
  const maxTokens = typeof bundle.max_tokens === 'number' ? bundle.max_tokens : 0
  const answerModel = bundle.answer_model ?? true
  const dlpProfile = bundle.dlp_profile || 'vn_standard'
  const minCover =
    typeof bundle.knowledge_fallback_min_cover === 'number'
      ? bundle.knowledge_fallback_min_cover
      : 0.35
  const extra = (bundle.extra && typeof bundle.extra === 'object' ? bundle.extra : {}) as Record<
    string,
    unknown
  >
  const renderMedia = extra.render_media !== false
  const capabilities = {
    input: {
      text: true,
      image: Boolean(bundle.capabilities?.input?.image),
      file: Boolean(bundle.capabilities?.input?.file),
      audio: Boolean(bundle.capabilities?.input?.audio),
    },
    output: {
      text: true,
      image: Boolean(bundle.capabilities?.output?.image),
      file: Boolean(bundle.capabilities?.output?.file),
      video: Boolean(bundle.capabilities?.output?.video),
    },
  }
  const refusalTemplates = (
    extra.refusal_templates && typeof extra.refusal_templates === 'object'
      ? extra.refusal_templates
      : {}
  ) as RefusalTemplatesMap

  const patchBundle = (patch: Partial<Bundle>) => {
    const next: Bundle = { ...bundle, ...patch }
    onChangeRawJson(JSON.stringify(next, null, 2))
  }

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="inline-flex rounded-md border border-slate-200 bg-slate-50 p-0.5 text-xs">
          <button
            type="button"
            onClick={() => setMode('visual')}
            className={`inline-flex items-center gap-1.5 rounded px-2.5 py-1 font-medium cursor-pointer transition-colors ${
              mode === 'visual'
                ? 'bg-white text-slate-900 shadow-2xs'
                : 'text-slate-600 hover:text-slate-900'
            }`}
          >
            <SlidersHorizontal className="h-3.5 w-3.5" />
            Cấu hình trực quan
          </button>
          <button
            type="button"
            onClick={() => setMode('json')}
            className={`inline-flex items-center gap-1.5 rounded px-2.5 py-1 font-medium cursor-pointer transition-colors ${
              mode === 'json'
                ? 'bg-white text-slate-900 shadow-2xs'
                : 'text-slate-600 hover:text-slate-900'
            }`}
          >
            <Code2 className="h-3.5 w-3.5" />
            JSON nâng cao (Pack)
          </button>
        </div>
        <span className="text-[11px] text-slate-500">
          {instructions.length.toLocaleString('vi-VN')} ký tự hướng dẫn
        </span>
      </div>

      {parseError && (
        <div className="rounded-md border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800">
          <strong>Lỗi cú pháp JSON:</strong> {parseError} — hãy chuyển sang tab <em>JSON nâng cao</em> để sửa trước khi lưu.
        </div>
      )}

      {mode === 'visual' ? (
        <div className="space-y-4 rounded-md border border-slate-200 bg-slate-50/50 p-4">
          <div className="space-y-1.5">
            <label className="block text-xs font-semibold text-slate-800">
              Hướng dẫn hành vi &amp; giọng điệu AI (S8 System Instructions)
            </label>
            <p className="text-[11px] text-slate-500">
              Chỉ mô tả vai trò, giọng điệu và quy cách xưng hô cho tổ chức này. Không cần dán bảng giá hay Q&amp;A vào đây (tri thức sống trong PostgreSQL). Tự động quét lộ khóa 0% LLM và nạp vào hàng rào chống lộ prompt S9.
            </p>
            <textarea
              rows={7}
              value={instructions}
              onChange={(e) => patchBundle({ instructions: e.target.value })}
              placeholder="Ví dụ: Bạn là trợ lý tư vấn nội bộ. Trả lời ngắn gọn, lịch sự bằng tiếng Việt, chỉ dựa trên tài liệu đã được kiểm chứng..."
              className="w-full rounded-md border border-slate-200 bg-white p-3 text-xs text-slate-900 focus:border-slate-900 focus:outline-none leading-relaxed"
            />
            <SystemPromptStudio
              instructions={instructions}
              onApplyPrompt={(nextPrompt) => patchBundle({ instructions: nextPrompt })}
            />
            <RefusalTemplatesEditor
              templates={refusalTemplates}
              onChange={(nextTemplates) =>
                patchBundle({
                  extra: { ...extra, refusal_templates: nextTemplates },
                })
              }
            />
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-1.5">
              <div className="flex items-center justify-between text-xs">
                <label className="font-semibold text-slate-800">Độ sáng tạo (Temperature)</label>
                <span className="font-mono font-semibold text-blue-700">{temperature.toFixed(2)}</span>
              </div>
              <input
                type="range"
                min={0}
                max={1}
                step={0.05}
                value={Math.min(1, Math.max(0, temperature))}
                onChange={(e) => patchBundle({ temperature: Number(e.target.value) })}
                className="w-full accent-slate-900 cursor-pointer"
              />
              <div className="flex justify-between text-[10px] text-slate-400">
                <span>0.00 (Bám sát tài liệu)</span>
                <span>1.00 (Linh hoạt)</span>
              </div>
            </div>

            <div className="space-y-1.5">
              <label className="block text-xs font-semibold text-slate-800">
                Giới hạn độ dài phản hồi (Max tokens)
              </label>
              <input
                type="number"
                min={0}
                max={16384}
                step={128}
                value={maxTokens}
                onChange={(e) => {
                  const val = Math.max(0, parseInt(e.target.value || '0', 10) || 0)
                  patchBundle({ max_tokens: val > 0 ? val : undefined })
                }}
                placeholder="0 = mặc định hệ thống"
                className="w-full rounded-md border border-slate-200 bg-white px-3 py-1.5 text-xs font-mono text-slate-900 focus:border-slate-900 focus:outline-none"
              />
              <p className="text-[10px] text-slate-400">
                Để 0 nếu dùng mặc định của cổng LLM (thường 2048–4096).
              </p>
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-1.5">
              <label className="block text-xs font-semibold text-slate-800">
                Hồ sơ bảo vệ dữ liệu nhạy cảm (DLP Profile)
              </label>
              <select
                value={dlpProfile}
                onChange={(e) => patchBundle({ dlp_profile: e.target.value })}
                className="w-full rounded-md border border-slate-200 bg-white px-3 py-1.5 text-xs text-slate-900 focus:border-slate-900 focus:outline-none"
              >
                <option value="vn_standard">vn_standard (Tiêu chuẩn Việt Nam — che CCCD/SĐT/Thẻ)</option>
                <option value="strict">strict (Nghiêm ngặt — che tối đa PII)</option>
                <option value="off">off (Tắt DLP)</option>
              </select>
            </div>

            <div className="space-y-1.5">
              <div className="flex items-center justify-between text-xs">
                <label className="font-semibold text-slate-800">Ngưỡng phủ tri thức RAG (Min Cover)</label>
                <span className="font-mono font-semibold text-blue-700">{minCover.toFixed(2)}</span>
              </div>
              <input
                type="range"
                min={0.1}
                max={0.9}
                step={0.05}
                value={Math.min(0.9, Math.max(0.1, minCover))}
                onChange={(e) => patchBundle({ knowledge_fallback_min_cover: Number(e.target.value) })}
                className="w-full accent-slate-900 cursor-pointer"
              />
              <div className="flex justify-between text-[10px] text-slate-400">
                <span>0.10 (Mở rộng RAG)</span>
                <span>0.90 (Chặt chẽ)</span>
              </div>
            </div>
          </div>

          <label className="flex items-start gap-2.5 rounded-md border border-slate-200 bg-white p-3 cursor-pointer">
            <input
              type="checkbox"
              checked={answerModel}
              onChange={(e) => patchBundle({ answer_model: e.target.checked })}
              className="mt-0.5 h-3.5 w-3.5 rounded border-slate-300 text-slate-900"
            />
            <span className="text-xs text-slate-700">
              <strong className="block text-slate-900">
                Bật mô hình sinh câu S8 (LLM Answer Synthesis)
              </strong>
              <span className="text-[11px] text-slate-500">
                Khi bật, hệ thống dùng cổng LLM của tổ chức để diễn đạt câu trả lời tự nhiên từ bằng chứng gốc (vẫn kiểm định 100% qua S9); khi tắt, trả nguyên văn đoạn trích (0% LLM).
              </span>
            </span>
          </label>

          <label className="flex items-start gap-2.5 rounded-md border border-slate-200 bg-white p-3 cursor-pointer">
            <input
              type="checkbox"
              checked={renderMedia}
              onChange={(e) =>
                patchBundle({
                  extra: { ...extra, render_media: e.target.checked },
                })
              }
              className="mt-0.5 h-3.5 w-3.5 rounded border-slate-300 text-slate-900"
            />
            <span className="text-xs text-slate-700">
              <strong className="block text-slate-900">
                Tự động hiển thị ảnh xem trước từ bằng chứng (Media Preview)
              </strong>
              <span className="text-[11px] text-slate-500">
                Khi câu trả lời hoặc trích dẫn có đường dẫn ảnh HTTPS hợp lệ, giao diện sẽ hiển thị thẻ xem trước an toàn (áp dụng cho mọi ngành hàng, không hardcode).
              </span>
            </span>
          </label>

          <div className="rounded-md border border-slate-200 bg-white p-3.5 space-y-3">
            <div>
              <strong className="block text-xs text-slate-900">
                Phân quyền Năng lực Bot 2 Đầu (Mặc định Text-Only)
              </strong>
              <p className="text-[11px] text-slate-500 mt-0.5">
                90% hội thoại đi thẳng Text-Only LLM (nhanh, rẻ). Chỉ bật thêm quyền đọc ảnh/tệp hoặc sinh đầu ra cho từng bot thật sự cần; mọi yêu cầu ngoài quyền bị chặn ngay tại S0 (0 token).
              </p>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
              <div className="rounded border border-slate-200 bg-slate-50/70 p-2.5 space-y-1.5">
                <div className="font-semibold text-slate-800">Đầu vào (Trước LLM)</div>
                <label className="flex items-center gap-2 text-slate-500">
                  <input type="checkbox" checked disabled className="h-3.5 w-3.5 rounded" />
                  <span>Văn bản (Text — mặc định)</span>
                </label>
                {([
                  ['image', 'Hình ảnh (Node Vision/OCR + Chặn Visual Injection)'],
                  ['file', 'Tệp đính kèm (PDF/DOCX/Text)'],
                  ['audio', 'Âm thanh (Audio)'],
                ] as const).map(([key, label]) => (
                  <label key={key} className="flex items-center gap-2 text-slate-700 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={capabilities.input[key]}
                      onChange={(e) =>
                        patchBundle({
                          capabilities: {
                            ...capabilities,
                            input: { ...capabilities.input, [key]: e.target.checked },
                          },
                        })
                      }
                      className="h-3.5 w-3.5 rounded border-slate-300 text-slate-900"
                    />
                    <span>{label}</span>
                  </label>
                ))}
              </div>
              <div className="rounded border border-slate-200 bg-slate-50/70 p-2.5 space-y-1.5">
                <div className="font-semibold text-slate-800">Đầu ra (Sau LLM)</div>
                <label className="flex items-center gap-2 text-slate-500">
                  <input type="checkbox" checked disabled className="h-3.5 w-3.5 rounded" />
                  <span>Văn bản (Text — mặc định)</span>
                </label>
                {([
                  ['image', 'Tạo hình ảnh (Image Gen)'],
                  ['file', 'Xuất tệp tin (File Export)'],
                  ['video', 'Tạo video (Video Gen)'],
                ] as const).map(([key, label]) => (
                  <label key={key} className="flex items-center gap-2 text-slate-700 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={capabilities.output[key]}
                      onChange={(e) =>
                        patchBundle({
                          capabilities: {
                            ...capabilities,
                            output: { ...capabilities.output, [key]: e.target.checked },
                          },
                        })
                      }
                      className="h-3.5 w-3.5 rounded border-slate-300 text-slate-900"
                    />
                    <span>{label}</span>
                  </label>
                ))}
              </div>
            </div>
          </div>
        </div>
      ) : (
        <textarea
          rows={16}
          value={rawJson}
          onChange={(e) => onChangeRawJson(e.target.value)}
          className="w-full rounded-md border border-slate-200 bg-slate-50 p-3 text-xs font-mono text-slate-800 focus:border-slate-900 focus:bg-white focus:outline-none"
        />
      )}
    </div>
  )
}
