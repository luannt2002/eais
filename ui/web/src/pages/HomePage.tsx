import { useQuery } from '@tanstack/react-query'
import {
  ArrowRight,
  Database,
  FileSearch,
  KeyRound,
  MessageSquareText,
  Scale,
  ShieldCheck,
} from 'lucide-react'
import { Link } from 'react-router-dom'
import { getApprovals, getAuditChain, getAuthMe, getDocuments } from '../api/client'
import { StatusBadge } from '../components/StatusBadge'
import { OnboardingWizardCard } from '../components/ui/OnboardingWizardCard'
import { useSessionStore } from '../store/session'

const WORKFLOW_STEPS = [
  {
    step: 'Bước 1',
    to: '/access',
    title: 'Kiểm tra quyền & Ủy quyền AI',
    desc: 'Xem vai trò, phạm vi dữ liệu được phép truy cập, hoặc cấp quyền tạm thời cho trợ lý AI và thu hồi bất cứ lúc nào.',
    icon: KeyRound,
  },
  {
    step: 'Bước 2',
    to: '/ingest',
    title: 'Nạp & quản lý tài liệu',
    desc: 'Tải lên quy trình, bảng giá, báo cáo (PDF, Word, Excel, Markdown…), xem danh sách kho hoặc xóa tài liệu trực tiếp.',
    icon: Database,
  },
  {
    step: 'Bước 3',
    to: '/query',
    title: 'Hỏi đáp AI an toàn',
    desc: 'Đặt câu hỏi bằng tiếng Việt. AI chỉ trả lời dựa trên bằng chứng xác thực và chủ động từ chối nếu thiếu căn cứ hoặc vượt quyền.',
    icon: MessageSquareText,
  },
  {
    step: 'Bước 4',
    to: '/evidence',
    title: 'Kiểm tra bằng chứng & lý do',
    desc: 'Xem chính xác AI đã trích từ đoạn tài liệu nào và dòng thời gian từng bước hệ thống chấp nhận hay từ chối.',
    icon: FileSearch,
  },
  {
    step: 'Bước 5',
    to: '/governance',
    title: 'Duyệt 4 mắt, Cấu hình & Kiểm toán',
    desc: 'Phê duyệt 4 mắt, chỉnh cấu hình tổ chức trực tiếp trong DB và tra cứu sổ nhật ký SHA-256 chống sửa xóa.',
    icon: Scale,
  },
]

export function HomePage() {
  const { baseUrl, token, tenantHint, setTenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const enabled = token.trim().length > 0

  const meQuery = useQuery({
    queryKey: ['auth-me', baseUrl, token, tenantHint],
    queryFn: () => getAuthMe(cfg),
    enabled,
  })
  const docsQuery = useQuery({
    queryKey: ['documents', baseUrl, token, tenantHint],
    queryFn: () => getDocuments(cfg),
    enabled,
  })
  const canReadApprovals = meQuery.data?.scope_all === true
  const canReadAudit = meQuery.data?.capabilities.includes('metrics.read') === true
  const pendingQuery = useQuery({
    queryKey: ['approvals-pending', baseUrl, token, tenantHint],
    queryFn: () => getApprovals(cfg, 'pending'),
    enabled: enabled && canReadApprovals,
  })
  const auditQuery = useQuery({
    queryKey: ['audit-chain', baseUrl, token, tenantHint],
    queryFn: () => getAuditChain(cfg),
    enabled: enabled && canReadAudit,
  })

  const docCount = docsQuery.data?.documents.length ?? 0
  const pendingCount = pendingQuery.data?.items.length ?? 0
  const auditCount = auditQuery.data?.count ?? 0
  const chainValid = auditQuery.data?.valid !== false

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <header className="min-h-14 px-4 sm:px-6 py-2.5 border-b border-slate-200 bg-white flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-base font-semibold text-slate-900">Tổng quan EAIS</h1>
        {meQuery.data && (
          <div className="flex items-center gap-2 text-xs text-slate-600">
            <span>Tổ chức:</span>
            <StatusBadge tone="success">{meQuery.data.active_tenant}</StatusBadge>
          </div>
        )}
      </header>

      <div className="p-4 sm:p-6 max-w-5xl space-y-6">
        <section className="rounded-xl border border-slate-200 bg-white p-5 sm:p-6 space-y-3">
          <div className="flex items-center gap-2.5">
            <div className="h-8 w-8 rounded-lg bg-slate-900 text-white flex items-center justify-center shrink-0">
              <ShieldCheck className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-base font-semibold text-slate-900">
                Chào mừng đến với Phòng Kiểm Soát AI Doanh Nghiệp
              </h2>
              <p className="text-xs text-slate-700">
                Mỗi tổ chức / trợ lý AI có kho tài liệu, vector, system prompt và chuỗi kiểm toán cách ly 100% qua PostgreSQL RLS.
              </p>
            </div>
          </div>

          {meQuery.data && (
            <div className="pt-2 flex flex-wrap items-center gap-2 text-xs text-slate-600">
              <span>Đang đăng nhập:</span>
              <span className="font-semibold text-slate-900">{meQuery.data.principal_id}</span>
              <span>·</span>
              <span>Vai trò:</span>
              {meQuery.data.roles.map((r) => (
                <StatusBadge key={r} tone="neutral">
                  {r}
                </StatusBadge>
              ))}
            </div>
          )}
        </section>

        {meQuery.data && meQuery.data.memberships.length > 0 && (
          <section className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h3 className="text-sm font-semibold text-slate-900">
                  Danh sách Tổ chức / Trợ lý AI của bạn ({meQuery.data.memberships.length})
                </h3>
                <p className="text-xs text-slate-700">
                  Chọn đúng trợ lý để quản lý kho tài liệu, cấu hình System Prompt và kiểm thử hội thoại riêng biệt.
                </p>
              </div>
            </div>
            <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3.5">
              {meQuery.data.memberships.map((m) => {
                const isActive = (tenantHint || meQuery.data!.active_tenant) === m.tenant_id
                return (
                  <div
                    key={`${m.tenant_id}:${m.workspace_id || ''}`}
                    className={`rounded-lg border p-4 bg-white flex flex-col justify-between gap-3 transition-colors ${
                      isActive ? 'border-emerald-600 ring-1 ring-emerald-500/30' : 'border-slate-300 hover:border-slate-400'
                    }`}
                  >
                    <div className="space-y-1.5">
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-sm font-semibold font-mono text-slate-900 truncate">
                          {m.tenant_id}
                        </span>
                        <StatusBadge tone={isActive ? 'success' : 'neutral'}>
                          {isActive ? 'Đang chọn' : 'Sẵn sàng'}
                        </StatusBadge>
                      </div>
                      <div className="text-xs text-slate-700 flex flex-wrap gap-1.5">
                        <span>Vai trò: {m.roles.join(', ')}</span>
                        {m.entity_scope && <span>· Phạm vi: {m.entity_scope}</span>}
                      </div>
                    </div>
                    <div className="flex items-center gap-2.5 pt-1">
                      {!isActive ? (
                        <button
                          type="button"
                          onClick={() => setTenantHint(m.tenant_id)}
                          className="flex-1 rounded-md bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 cursor-pointer"
                        >
                          Chọn trợ lý này
                        </button>
                      ) : (
                        <>
                          <Link
                            to="/ingest"
                            className="flex-1 text-center rounded-md border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
                          >
                            Kho tài liệu
                          </Link>
                          <Link
                            to="/governance?tab=config"
                            className="flex-1 text-center rounded-md border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
                          >
                            Cấu hình
                          </Link>
                          <Link
                            to="/query"
                            className="flex-1 text-center rounded-md bg-slate-900 px-2.5 py-1.5 text-xs font-medium text-white hover:bg-slate-800"
                          >
                            Hỏi đáp
                          </Link>
                        </>
                      )}
                    </div>
                  </div>
                )
              })}
            </div>
          </section>
        )}

        <OnboardingWizardCard
          activeTenant={tenantHint || meQuery.data?.active_tenant || ''}
          docCount={docCount}
          auditCount={auditCount}
          chainValid={chainValid}
        />

        <section className="grid grid-cols-2 lg:grid-cols-4 gap-4">
          <Link to="/ingest" className="rounded-lg border border-slate-200 bg-white p-4 hover:border-slate-400 transition-colors">
            <div className="text-xs text-slate-500">Tài liệu trong kho</div>
            <div className="text-2xl font-semibold text-slate-900 mt-1 tabular-nums">{docCount}</div>
            <div className="text-[11px] text-slate-400 mt-1">Lưu trực tiếp trên PostgreSQL</div>
          </Link>
          <Link to="/governance" className="rounded-lg border border-slate-200 bg-white p-4 hover:border-slate-400 transition-colors">
            <div className="text-xs text-slate-500">Phiếu chờ duyệt 4 mắt</div>
            <div className="text-2xl font-semibold text-slate-900 mt-1 tabular-nums">{pendingCount}</div>
            <div className="text-[11px] text-slate-400 mt-1">Yêu cầu đang chờ quản lý</div>
          </Link>
          <Link to="/governance" className="rounded-lg border border-slate-200 bg-white p-4 hover:border-slate-400 transition-colors">
            <div className="text-xs text-slate-500">Sự kiện kiểm toán</div>
            <div className="text-2xl font-semibold text-slate-900 mt-1 tabular-nums">{auditCount}</div>
            <div className="text-[11px] text-slate-400 mt-1">Khóa nối đuôi SHA-256</div>
          </Link>
          <div className="rounded-lg border border-slate-200 bg-white p-4">
            <div className="text-xs text-slate-500">Toàn vẹn nhật ký</div>
            <div className="mt-2">
              <StatusBadge tone={chainValid ? 'success' : 'danger'}>
                {chainValid ? 'Nguyên vẹn 100%' : 'Cảnh báo lệch băm'}
              </StatusBadge>
            </div>
            <div className="text-[11px] text-slate-400 mt-2">Chống sửa xóa dữ liệu</div>
          </div>
        </section>

        <section className="space-y-3">
          <h3 className="text-sm font-semibold text-slate-800">
            5 bước sử dụng &amp; trải nghiệm nhanh
          </h3>
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
            {WORKFLOW_STEPS.map(({ step, to, title, desc, icon: Icon }) => (
              <Link
                key={to}
                to={to}
                className="group rounded-lg border border-slate-200 bg-white p-5 flex flex-col justify-between gap-4 hover:border-slate-400 hover:shadow-sm transition-all"
              >
                <div className="space-y-2.5">
                  <div className="flex items-center justify-between">
                    <span className="text-[11px] font-semibold uppercase tracking-wide text-blue-600">
                      {step}
                    </span>
                    <Icon className="h-4 w-4 text-slate-400 group-hover:text-slate-800 transition-colors" />
                  </div>
                  <div className="text-sm font-semibold text-slate-900">{title}</div>
                  <p className="text-xs text-slate-600 leading-relaxed">{desc}</p>
                </div>
                <div className="inline-flex items-center gap-1 text-xs font-medium text-slate-700 group-hover:text-blue-600">
                  Mở chức năng
                  <ArrowRight className="h-3.5 w-3.5" />
                </div>
              </Link>
            ))}
          </div>
        </section>
      </div>
    </div>
  )
}
