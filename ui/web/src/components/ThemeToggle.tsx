import { Monitor, Moon, Sun } from 'lucide-react'
import type { ComponentType } from 'react'
import { useThemeStore, type ThemeMode } from '../store/theme'

const OPTIONS: { mode: ThemeMode; label: string; Icon: ComponentType<{ className?: string }> }[] = [
  { mode: 'light', label: 'Nền sáng', Icon: Sun },
  { mode: 'system', label: 'Theo hệ thống', Icon: Monitor },
  { mode: 'dark', label: 'Nền tối', Icon: Moon },
]

export function ThemeToggle() {
  const { mode, setMode } = useThemeStore()
  return (
    <div
      role="radiogroup"
      aria-label="Giao diện"
      className="grid grid-cols-3 gap-0.5 rounded-md border border-slate-200 bg-slate-100 p-0.5"
    >
      {OPTIONS.map(({ mode: value, label, Icon }) => {
        const active = mode === value
        return (
          <button
            key={value}
            type="button"
            role="radio"
            aria-checked={active}
            aria-label={label}
            title={label}
            onClick={() => setMode(value)}
            className={`inline-flex items-center justify-center rounded py-1 transition-colors duration-150 cursor-pointer ${
              active ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-800'
            }`}
          >
            <Icon className="h-3.5 w-3.5" />
          </button>
        )
      })}
    </div>
  )
}
