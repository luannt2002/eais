import { Layers } from 'lucide-react'
import { useSearchParams } from 'react-router-dom'
import { ConnectorsCatalogPanel } from '../components/operations/ConnectorsCatalogPanel'
import { ReleaseGatePanel } from '../components/operations/ReleaseGatePanel'
import { ReportsReconciliationPanel } from '../components/operations/ReportsReconciliationPanel'
import { PageHeader } from '../components/ui/PageHeader'
import { TabNav } from '../components/ui/TabNav'

type OpsTab = 'reports' | 'connectors' | 'release'

const TABS: { key: OpsTab; label: string }[] = [
  { key: 'reports', label: 'Đối soát & Phiếu chênh lệch' },
  { key: 'connectors', label: 'Kho Kết nối (Connectors)' },
  { key: 'release', label: 'Cổng phát hành (Release Gate)' },
]

function parseTab(raw: string | null): OpsTab {
  return TABS.some((t) => t.key === raw) ? (raw as OpsTab) : 'reports'
}

export function OperationsPage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const tab = parseTab(searchParams.get('tab'))

  return (
    <div className="flex-1 flex flex-col">
      <PageHeader
        icon={Layers}
        title="Đối soát, Kết nối & Phát hành"
        subtitle="Báo cáo hiện trường Source of Truth, thư viện Connector Template theo tenant và cổng kiểm định phát hành."
        actions={
          <TabNav
            items={TABS}
            value={tab}
            onChange={(key) => setSearchParams({ tab: key }, { replace: true })}
          />
        }
      />

      <div className="p-4 sm:p-6 max-w-6xl w-full mx-auto">
        {tab === 'reports' && <ReportsReconciliationPanel />}
        {tab === 'connectors' && <ConnectorsCatalogPanel />}
        {tab === 'release' && <ReleaseGatePanel />}
      </div>
    </div>
  )
}
