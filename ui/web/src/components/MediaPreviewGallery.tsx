import { ExternalLink, Image as ImageIcon } from 'lucide-react'
import { useState } from 'react'

const IMAGE_URL_RE = /https:\/\/[^\s"'<>)\]]+\.(?:png|jpe?g|webp|gif)(?:\?[^\s"'<>)\]]*)?/gi

export function extractSafeImageUrls(texts: Array<string | undefined>): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const raw of texts) {
    if (!raw) continue
    const matches = raw.match(IMAGE_URL_RE)
    if (!matches) continue
    for (const m of matches) {
      const cleaned = m.replace(/[.,;:!?]+$/, '')
      if (seen.has(cleaned)) continue
      seen.add(cleaned)
      out.push(cleaned)
      if (out.length >= 8) return out
    }
  }
  return out
}

export function MediaPreviewGallery({
  urls,
  enabled = true,
}: {
  urls: string[]
  enabled?: boolean
}) {
  const [failed, setFailed] = useState<Record<string, boolean>>({})

  if (!enabled || urls.length === 0) return null
  const visible = urls.filter((u) => !failed[u])
  if (visible.length === 0) return null

  return (
    <div className="pt-2 space-y-1.5">
      <div className="flex items-center gap-1.5 text-[11px] font-medium text-slate-500">
        <ImageIcon className="h-3.5 w-3.5" />
        <span>Ảnh trích xuất từ bằng chứng ({visible.length})</span>
      </div>
      <div className="flex flex-wrap gap-2">
        {visible.map((url) => (
          <a
            key={url}
            href={url}
            target="_blank"
            rel="noopener noreferrer"
            className="group relative block h-24 w-24 overflow-hidden rounded-md border border-slate-200 bg-slate-100 hover:border-slate-400 transition-colors"
            title="Mở ảnh gốc"
          >
            <img
              src={url}
              alt="Ảnh minh họa từ tài liệu"
              loading="lazy"
              referrerPolicy="no-referrer"
              onError={() => setFailed((prev) => ({ ...prev, [url]: true }))}
              className="h-full w-full object-cover group-hover:scale-105 transition-transform"
            />
            <span className="absolute right-1 top-1 rounded bg-slate-900/70 p-0.5 text-white opacity-0 group-hover:opacity-100 transition-opacity">
              <ExternalLink className="h-3 w-3" />
            </span>
          </a>
        ))}
      </div>
    </div>
  )
}
