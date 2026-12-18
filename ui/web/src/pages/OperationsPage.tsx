import { useQuery } from '@tanstack/react-query'
import { Layers } from 'lucide-react'
import { useMemo } from 'react'
import { useSearchParams } from 'react-router-dom'
import { getAuthMe } from '../api/client'
import { ConnectorsCatalogPanel } from '../components/operations/ConnectorsCatalogPanel'
import { ReleaseGatePanel } from '../components/operations/ReleaseGatePanel'
import { ReportsReconciliationPanel } from '../components/operations/ReportsReconciliationPanel'
import { PageHeader } from '../components/ui/PageHeader'
import { TabNav } from '../components/ui/TabNav'
import { useSessionStore } from '../store/session'

type OpsTab = 'reports' | 'connectors' | 'release'

const ALL_TABS: { key: OpsTab; label: string; anyCapabilities: string[] }[] = [
  { key: 'reports', label: 'Đối soát & Phiếu chênh lệch', anyCapabilities: ['reports.manage'] },
  { key: 'connectors', label: 'Kho Kết nối (Connectors)', anyCapabilities: ['sql.admin', 'tools.manage'] },
  { key: 'release', label: 'Cổng phát hành (Release Gate)', anyCapabilities: ['reports.manage', 'sql.admin', 'tools.manage'] },
]

export function OperationsPage() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const [searchParams, setSearchParams] = useSearchParams()

  const meQuery = useQuery({
    queryKey: ['auth-me', baseUrl, token, tenantHint],
    queryFn: () => getAuthMe({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0,
    retry: false,
  })

  const visibleTabs = useMemo(() => {
    const me = meQuery.data
    if (!me) return ALL_TABS
    const fullScope = Boolean(me.scope_all && !me.delegated)
    const capSet = new Set(me.capabilities ?? [])
    return ALL_TABS.filter((t) => fullScope || t.anyCapabilities.some((c) => capSet.has(c)))
  }, [meQuery.data])

  const rawTab = searchParams.get('tab') as OpsTab | null
  const tab: OpsTab =
    rawTab && visibleTabs.some((t) => t.key === rawTab)
      ? rawTab
      : (visibleTabs[0]?.key ?? 'reports')

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <PageHeader
        icon={Layers}
        title="Đối soát, Kết nối & Phát hành"
        subtitle="Báo cáo hiện trường Source of Truth, thư viện Connector Template theo tenant và cổng kiểm định phát hành."
        actions={
          visibleTabs.length > 0 ? (
            <TabNav
              items={visibleTabs}
              value={tab}
              onChange={(key) => setSearchParams({ tab: key }, { replace: true })}
            />
          ) : undefined
        }
      />

      <div className="flex-1 overflow-y-auto p-4 sm:p-6">
        <div className="max-w-6xl mx-auto space-y-6">
          {tab === 'reports' && <ReportsReconciliationPanel />}
          {tab === 'connectors' && <ConnectorsCatalogPanel />}
          {tab === 'release' && <ReleaseGatePanel />}
        </div>
      </div>
    </div>
  )
}
