import type { TenantHarness, TenantWorkbenchConfig } from '../../api/sheetops'

export type WorkbenchLayoutKey = 'task_hub' | 'classic_tabs'

export interface WorkbenchLayoutDescriptor {
  key: WorkbenchLayoutKey
  label: string
  showDeadlineStrip: boolean
  showCommandBar: boolean
  showTaskHub: boolean
}

const WORKBENCH_LAYOUTS: Record<WorkbenchLayoutKey, WorkbenchLayoutDescriptor> = {
  task_hub: {
    key: 'task_hub',
    label: 'Bàn làm việc theo đầu việc (Task-First)',
    showDeadlineStrip: true,
    showCommandBar: true,
    showTaskHub: true,
  },
  classic_tabs: {
    key: 'classic_tabs',
    label: 'Bàn làm việc 2 tab tiêu chuẩn',
    showDeadlineStrip: false,
    showCommandBar: true,
    showTaskHub: false,
  },
}

export function resolveTenantWorkbenchLayout(
  tenantCfg?: TenantWorkbenchConfig,
  harness?: TenantHarness,
): WorkbenchLayoutDescriptor {
  const explicit = (tenantCfg?.ui_layout || '').trim().toLowerCase()
  if (explicit === 'task_hub' || explicit === 'classic_tabs') {
    return WORKBENCH_LAYOUTS[explicit]
  }
  if ((harness?.handlers?.length ?? 0) > 0) {
    return WORKBENCH_LAYOUTS.task_hub
  }
  return WORKBENCH_LAYOUTS.classic_tabs
}
