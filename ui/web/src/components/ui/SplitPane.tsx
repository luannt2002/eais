import { useCallback, useEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode } from 'react'

function clamp(v: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, v))
}

export interface ResizableOptions {
  storageKey: string
  defaultWidth: number
  minWidth: number
  maxWidth: number
  direction?: 'left' | 'right'
}

export function useResizableWidth({
  storageKey,
  defaultWidth,
  minWidth,
  maxWidth,
  direction = 'left',
}: ResizableOptions) {
  const [width, setWidth] = useState<number>(() => {
    try {
      const saved = Number(window.localStorage.getItem(storageKey))
      if (Number.isFinite(saved) && saved >= minWidth && saved <= maxWidth) {
        return saved
      }
    } catch {
      // Ignore storage errors in restricted environments.
    }
    return defaultWidth
  })
  const [dragging, setDragging] = useState(false)
  const startXRef = useRef(0)
  const startWidthRef = useRef(defaultWidth)

  useEffect(() => {
    try {
      window.localStorage.setItem(storageKey, String(width))
    } catch {
      // Ignore storage errors.
    }
  }, [storageKey, width])

  const onPointerDown = useCallback(
    (e: PointerEvent<HTMLDivElement>) => {
      e.preventDefault()
      e.currentTarget.setPointerCapture(e.pointerId)
      startXRef.current = e.clientX
      startWidthRef.current = width
      setDragging(true)
      document.body.style.userSelect = 'none'
      document.body.style.cursor = 'col-resize'
    },
    [width],
  )

  const onPointerMove = useCallback(
    (e: PointerEvent<HTMLDivElement>) => {
      if (!dragging) return
      const delta = e.clientX - startXRef.current
      const next = direction === 'left' ? startWidthRef.current + delta : startWidthRef.current - delta
      setWidth(clamp(Math.round(next), minWidth, maxWidth))
    },
    [direction, dragging, maxWidth, minWidth],
  )

  const stopDrag = useCallback((e: PointerEvent<HTMLDivElement>) => {
    if (e.currentTarget.hasPointerCapture(e.pointerId)) {
      e.currentTarget.releasePointerCapture(e.pointerId)
    }
    setDragging(false)
    document.body.style.userSelect = ''
    document.body.style.cursor = ''
  }, [])

  const onKeyDown = useCallback(
    (e: KeyboardEvent<HTMLDivElement>) => {
      const step = e.shiftKey ? 32 : 16
      if (e.key === 'ArrowLeft') {
        e.preventDefault()
        setWidth((w) => clamp(direction === 'left' ? w - step : w + step, minWidth, maxWidth))
      } else if (e.key === 'ArrowRight') {
        e.preventDefault()
        setWidth((w) => clamp(direction === 'left' ? w + step : w - step, minWidth, maxWidth))
      } else if (e.key === 'Home') {
        e.preventDefault()
        setWidth(minWidth)
      } else if (e.key === 'End') {
        e.preventDefault()
        setWidth(maxWidth)
      }
    },
    [direction, maxWidth, minWidth],
  )

  const reset = useCallback(() => setWidth(defaultWidth), [defaultWidth])

  return {
    width,
    dragging,
    reset,
    handleProps: {
      onPointerDown,
      onPointerMove,
      onPointerUp: stopDrag,
      onPointerCancel: stopDrag,
      onKeyDown,
      onDoubleClick: reset,
    },
  }
}

export function ResizeHandle({
  dragging,
  label = 'Kéo để thay đổi kích thước khung (nhấp đúp để đặt lại)',
  className = '',
  ...handlers
}: {
  dragging: boolean
  label?: string
  className?: string
  onPointerDown: (e: PointerEvent<HTMLDivElement>) => void
  onPointerMove: (e: PointerEvent<HTMLDivElement>) => void
  onPointerUp: (e: PointerEvent<HTMLDivElement>) => void
  onPointerCancel: (e: PointerEvent<HTMLDivElement>) => void
  onKeyDown: (e: KeyboardEvent<HTMLDivElement>) => void
  onDoubleClick: () => void
}) {
  return (
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label={label}
      title={label}
      tabIndex={0}
      className={`group relative hidden lg:flex w-2.5 shrink-0 cursor-col-resize items-center justify-center select-none touch-none focus:outline-none ${className}`}
      {...handlers}
    >
      <div
        className={`h-full w-px transition-all ${
          dragging ? 'w-0.5 bg-brand' : 'bg-line group-hover:w-0.5 group-hover:bg-brand/70 group-focus-visible:w-0.5 group-focus-visible:bg-brand'
        }`}
      />
    </div>
  )
}

export function SplitPane({
  storageKey,
  defaultWidth = 340,
  minWidth = 240,
  maxWidth = 560,
  minRightWidth = 300,
  left,
  right,
  className = '',
}: {
  storageKey: string
  defaultWidth?: number
  minWidth?: number
  maxWidth?: number
  minRightWidth?: number
  left: ReactNode
  right: ReactNode
  className?: string
}) {
  const containerRef = useRef<HTMLDivElement | null>(null)
  const [containerWidth, setContainerWidth] = useState<number>(0)

  useEffect(() => {
    const el = containerRef.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver((entries) => {
      const w = entries[0]?.contentRect.width ?? 0
      if (w > 0) setContainerWidth(Math.round(w))
    })
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  const dynamicMax =
    containerWidth > 0
      ? Math.max(minWidth, Math.min(maxWidth, containerWidth - minRightWidth - 12))
      : maxWidth

  const { width, dragging, handleProps } = useResizableWidth({
    storageKey,
    defaultWidth,
    minWidth,
    maxWidth: dynamicMax,
  })

  const effectiveWidth = containerWidth > 0 ? clamp(width, minWidth, dynamicMax) : width

  return (
    <div ref={containerRef} className={`flex flex-col lg:flex-row min-h-0 flex-1 ${className}`}>
      <div className="w-full lg:w-auto lg:shrink-0 min-w-0 lg:h-full">
        <div className="lg:hidden">{left}</div>
        <div className="hidden lg:block h-full" style={{ width: effectiveWidth }}>
          {left}
        </div>
      </div>
      <ResizeHandle dragging={dragging} {...handleProps} />
      <div className="flex-1 min-w-0 lg:h-full">{right}</div>
    </div>
  )
}
