export interface TabItem<T extends string = string> {
  key: T
  label: string
}

interface TabNavProps<T extends string> {
  items: TabItem<T>[]
  value: T
  onChange: (key: T) => void
}

export function TabNav<T extends string>({ items, value, onChange }: TabNavProps<T>) {
  return (
    <div
      role="tablist"
      className="flex items-center gap-1 rounded-control border border-line bg-surface-muted p-1 overflow-x-auto max-w-full"
    >
      {items.map((item) => {
        const active = item.key === value
        return (
          <button
            key={item.key}
            role="tab"
            aria-selected={active}
            type="button"
            onClick={() => onChange(item.key)}
            className={`px-3 py-1.5 text-xs font-medium rounded whitespace-nowrap shrink-0 transition-colors ${
              active
                ? 'bg-slate-900 text-white'
                : 'text-ink-muted hover:text-ink hover:bg-surface'
            }`}
          >
            {item.label}
          </button>
        )
      })}
    </div>
  )
}
