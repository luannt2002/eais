import { ChevronLeft, ChevronRight, Search } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Button } from './Button'

export function useClientPagination<T>(items: T[], pageSize = 12) {
  const [page, setPage] = useState(1)
  const totalPages = Math.max(1, Math.ceil(items.length / pageSize))
  const safePage = Math.min(page, totalPages)
  const start = (safePage - 1) * pageSize
  const pageItems = useMemo(() => items.slice(start, start + pageSize), [items, start, pageSize])

  return {
    page: safePage,
    totalPages,
    totalItems: items.length,
    startIndex: items.length === 0 ? 0 : start + 1,
    endIndex: Math.min(start + pageSize, items.length),
    pageItems,
    setPage,
    resetPage: () => setPage(1),
  }
}

export function ListSearchBar({
  value,
  onChange,
  placeholder = 'Tìm kiếm...',
  right,
}: {
  value: string
  onChange: (v: string) => void
  placeholder?: string
  right?: React.ReactNode
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="relative flex-1 min-w-[220px] max-w-sm">
        <Search className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-ink-subtle" />
        <input
          type="search"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          className="h-9 w-full rounded-control border border-line-strong bg-surface pl-8 pr-3 text-xs text-ink placeholder:text-ink-subtle focus:border-ink focus:outline-none"
        />
      </div>
      {right && <div className="flex flex-wrap items-center gap-2">{right}</div>}
    </div>
  )
}

export function PaginationBar({
  page,
  totalPages,
  totalItems,
  startIndex,
  endIndex,
  onPageChange,
}: {
  page: number
  totalPages: number
  totalItems: number
  startIndex: number
  endIndex: number
  onPageChange: (next: number) => void
}) {
  if (totalItems === 0) return null
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 pt-3 border-t border-line text-xs text-ink-muted">
      <span className="tabular-nums">
        Hiển thị <strong className="text-ink">{startIndex}–{endIndex}</strong> / <strong className="text-ink">{totalItems}</strong> mục
      </span>
      <div className="flex items-center gap-1.5">
        <Button
          variant="secondary"
          size="sm"
          disabled={page <= 1}
          icon={<ChevronLeft className="h-3.5 w-3.5" />}
          onClick={() => onPageChange(page - 1)}
        >
          Trước
        </Button>
        <span className="px-2 tabular-nums text-ink">
          Trang {page} / {totalPages}
        </span>
        <Button
          variant="secondary"
          size="sm"
          disabled={page >= totalPages}
          onClick={() => onPageChange(page + 1)}
        >
          Sau
          <ChevronRight className="h-3.5 w-3.5" />
        </Button>
      </div>
    </div>
  )
}

export function CursorPaginationBar({
  itemCount,
  total,
  pageIndex,
  hasPrev,
  hasNext,
  loading,
  onPrev,
  onNext,
}: {
  itemCount: number
  total?: number
  pageIndex: number
  hasPrev: boolean
  hasNext: boolean
  loading?: boolean
  onPrev: () => void
  onNext: () => void
}) {
  if (itemCount === 0 && !hasPrev) return null
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 pt-3 border-t border-line text-xs text-ink-muted">
      <span className="tabular-nums">
        Hiển thị <strong className="text-ink">{itemCount}</strong>
        {typeof total === 'number' && total > 0 ? (
          <>
            {' '}
            / <strong className="text-ink">{total}</strong> mục
          </>
        ) : (
          ' mục'
        )}
      </span>
      <div className="flex items-center gap-1.5">
        <Button
          variant="secondary"
          size="sm"
          disabled={!hasPrev || loading}
          icon={<ChevronLeft className="h-3.5 w-3.5" />}
          onClick={onPrev}
        >
          Trang trước
        </Button>
        <span className="px-2 tabular-nums text-ink">Trang {pageIndex + 1}</span>
        <Button variant="secondary" size="sm" disabled={!hasNext || loading} onClick={onNext}>
          Trang sau
          <ChevronRight className="h-3.5 w-3.5" />
        </Button>
      </div>
    </div>
  )
}
