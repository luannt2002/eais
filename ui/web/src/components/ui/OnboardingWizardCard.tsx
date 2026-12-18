import { ArrowRight, CheckCircle2, Circle, Rocket } from 'lucide-react'
import { Link } from 'react-router-dom'

interface Props {
  activeTenant: string
  docCount: number
  auditCount: number
  chainValid: boolean
}

export function OnboardingWizardCard({ activeTenant, docCount, auditCount, chainValid }: Props) {
  const steps = [
    {
      num: '01',
      title: 'Tạo Workspace & Phân trần quyền',
      desc: 'Tách biệt không gian dự án, gắn thành viên và trần quyền CRUD trước khi khởi tạo Bot AI.',
      to: '/workspaces',
      done: Boolean(activeTenant),
      cta: 'Mở Workspaces',
    },
    {
      num: '02',
      title: 'Nạp tài liệu & Khởi tạo Bot',
      desc: 'Tải lên bảng giá / quy trình (PDF, Word, Excel) hoặc kết nối DB chỉ đọc trong Bot Studio.',
      to: '/ingest',
      done: docCount > 0,
      cta: docCount > 0 ? `Đã có ${docCount} tài liệu` : 'Nạp tài liệu đầu tiên',
    },
    {
      num: '03',
      title: 'Hỏi thử & Chạy Cổng Phát hành',
      desc: 'Kiểm thử câu hỏi thật với bằng chứng S9 và kiểm tra các cổng phát hành trước khi chạy chính thức.',
      to: '/operations',
      done: auditCount > 0 && chainValid,
      cta: 'Mở Cổng Phát hành',
    },
  ]
  const doneCount = steps.filter((s) => s.done).length

  return (
    <section className="rounded-card border border-line bg-surface p-4 shadow-card space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Rocket className="h-4 w-4 text-accent" />
          <div>
            <h2 className="text-sm font-semibold text-ink">
              Hướng dẫn Onboard 3 bước ({doneCount}/3 hoàn tất)
            </h2>
            <p className="text-xs text-ink-subtle">
              Lộ trình nhanh cho người mới đưa bot <span className="font-mono font-medium text-ink">{activeTenant || 'hiện tại'}</span> lên vận hành chuẩn EAIS.
            </p>
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
        {steps.map((s) => (
          <div
            key={s.num}
            className="rounded-control border border-line bg-surface-muted/50 p-3.5 flex flex-col justify-between gap-3"
          >
            <div className="space-y-1.5">
              <div className="flex items-center justify-between gap-2">
                <span className="font-mono text-[11px] font-semibold text-accent">BƯỚC {s.num}</span>
                {s.done ? (
                  <CheckCircle2 className="h-4 w-4 text-ok" />
                ) : (
                  <Circle className="h-4 w-4 text-ink-subtle" />
                )}
              </div>
              <div className="text-xs font-semibold text-ink">{s.title}</div>
              <p className="text-[11px] text-ink-subtle leading-relaxed">{s.desc}</p>
            </div>
            <Link
              to={s.to}
              className="inline-flex items-center justify-between rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs font-medium text-ink hover:border-accent hover:text-accent"
            >
              <span>{s.cta}</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </div>
        ))}
      </div>
    </section>
  )
}
