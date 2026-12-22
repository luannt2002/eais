# EAIS Design System — Token Table, Component Matrix & SplitPane Specs

## 1. Semantic Tokens (`ui/web/src/index.css`)
| Role | Utility | Light Mode | Dark Mode | Usage |
|---|---|---|---|---|
| **Page Canvas** | `bg-canvas` | `#f8fafc` | `#0b1220` | Outer viewport background |
| **Card / Panel** | `bg-surface` + `border border-line` + `rounded-card` | `#ffffff` | `#111a2e` | Primary elevated cards |
| **Subtle Fill** | `bg-surface-muted` | `#f1f5f9` | `#16213a` | Table heads, code blocks, sub-panels |
| **Ink Hierarchy** | `text-ink` / `text-ink-muted` / `text-ink-subtle` | `#0f172a` / `#475569` / `#64748b` | `#e6ecf5` / `#a8b5cc` / `#8494b0` | Headings, body, captions |
| **Brand Primary** | `bg-brand` / `hover:bg-brand-hover` / `bg-brand-soft` | `#1e40af` / `#1e3a8a` / `#eff6ff` | `#3b82f6` / `#2563eb` / `#172554` | Solid primary buttons, active nav, focus rings |
| **Brand Accent** | `text-brand-accent` / `.brand-dot` | `#dc2626` | `#ef4444` | 6px title dot, thin 2px accent rules ONLY |
| **Brand Gradient** | `.bg-brand-gradient` / `.bg-brand-gradient-h` | `135deg #1e40af → #dc2626` | `135deg #2563eb → #dc2626` | Hero CTA, PageHeader icon tile, progress bars |
| **Semantic Status** | `ok`/`ok-soft`, `warn`/`warn-soft`, `danger`/`danger-soft` | Emerald / Amber / Rose | Tuned dark tints | Verified, draft/warning, error/blocked/delete |

## 2. Component → Color Usage Matrix
| Component | Style Rule | Avoid |
|---|---|---|
| **Page CTA (1/screen)** | `<Button variant="brand">` for Login / Create Bot / Activate | Gradient on >1 button per card |
| **Form / Table Action** | `<Button variant="primary">` (`bg-brand text-white`) | `bg-slate-900` (invisible in Dark) |
| **Secondary / Cancel** | `<Button variant="secondary">` (`border-line-strong`) | Low-contrast ghost buttons |
| **Destructive Action** | `<Button variant="danger">` + `<ConfirmDialog>` | `window.confirm()` or brand gradient |
| **Page Header** | `PageHeader` with `.bg-brand-gradient` tile + `.brand-dot` | Loud full-width gradient banners |
| **Active Nav** | `bg-accent-soft text-accent` + 2px left indicator | Multi-color filled nav boxes |
| **Alerts** | `<InlineAlert tone="info\|success\|warning\|danger">` | Ad-hoc `rose-50` / `emerald-50` divs |
| **Form Controls** | `<Field>` + `<TextInput>` / `<SelectInput>` / `<TextArea>` (36px) | Copy-pasting `INPUT_CLS` |
| **Empty States** | `<EmptyState icon={...} title="..." description="..." action={...} />` | Blank panels / empty `Workspace: ` |

## 3. Resizable Split Layouts (`SplitPane` & `ResizeHandle`)
- Use `useResizableWidth` + `<ResizeHandle>` for sidebars (`210px–380px`) and 2-column inspector workspaces (`SplitPane`: Chat+Evidence, List+Detail, SQL+Results).
- Require Pointer Events with `setPointerCapture`, `user-select: none` while dragging, `role="separator"` + `tabIndex={0}` keyboard `ArrowLeft`/`ArrowRight`, double-click reset, `localStorage` persistence, and mobile stack collapse (`< lg`).
