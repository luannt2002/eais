import { useQuery } from '@tanstack/react-query'
import { ArrowLeft, FileSpreadsheet, Settings2 } from 'lucide-react'
import { useState } from 'react'
import { getAuthMe } from '../api/client'
import { getSheetOpsAsset, getSheetOpsProfiles, type TenantHarness } from '../api/sheetops'
import { SheetOpsAuditTab } from '../components/sheetops/SheetOpsAuditTab'
import { SheetOpsHarnessPanel } from '../components/sheetops/SheetOpsHarnessPanel'
import { SheetOpsIntentBar } from '../components/sheetops/SheetOpsIntentBar'
import { SheetOpsPlaybookTab } from '../components/sheetops/SheetOpsPlaybookTab'
import { SheetOpsRulesTab } from '../components/sheetops/SheetOpsRulesTab'
import { SheetOpsSolveTab } from '../components/sheetops/SheetOpsSolveTab'
import { Button } from '../components/ui/Button'
import { PageHeader } from '../components/ui/PageHeader'
import { TabNav } from '../components/ui/TabNav'
import { useSessionStore } from '../store/session'

type MainFlow = 'audit' | 'solve'
type SettingsTab = 'harness' | 'playbook' | 'rules'

export function SheetOpsPage() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const [flow, setFlow] = useState<MainFlow>('audit')
  const [showSettings, setShowSettings] = useState(false)
  const [settingsTab, setSettingsTab] = useState<SettingsTab>('harness')

  const meQuery = useQuery({
    queryKey: ['auth-me', baseUrl, token, tenantHint],
    queryFn: () => getAuthMe(cfg),
    enabled: token.trim().length > 0,
    retry: false,
  })

  const canManage = Boolean(
    (meQuery.data?.scope_all && !meQuery.data?.delegated) ||
      (meQuery.data?.capabilities ?? []).includes('sheetops.manage'),
  )

  const profilesQuery = useQuery({
    queryKey: ['sheetops-profiles', cfg.baseUrl, cfg.tenantHint],
    queryFn: () => getSheetOpsProfiles(cfg),
  })

  const harnessQuery = useQuery({
    queryKey: ['sheetops-harness', cfg.baseUrl, cfg.tenantHint],
    queryFn: async () => {
      try {
        const res = await getSheetOpsAsset<TenantHarness>(cfg, 'harness', 'default')
        return res.content_json
      } catch {
        return undefined
      }
    },
  })

  const tenantCfg = profilesQuery.data?.config
  const ruleProfiles = profilesQuery.data?.rule_profiles ?? []
  const ruleLabels = profilesQuery.data?.rule_labels ?? {}
  const docxTemplates = profilesQuery.data?.docx_templates ?? []
  const harness = harnessQuery.data

  return (
    <div className="min-h-full bg-canvas">
      <PageHeader
        icon={FileSpreadsheet}
        title={tenantCfg?.title || 'Số liệu & Kiểm toán Bảng tính'}
        subtitle={
          tenantCfg?.subtitle ||
          'Kiểm toán công thức Excel & Google Sheets, cân đối phương án không âm và xuất đồng bộ bộ hồ sơ.'
        }
        actions={
          canManage ? (
            <Button variant="secondary" size="sm" onClick={() => setShowSettings((v) => !v)}>
              {showSettings ? (
                <>
                  <ArrowLeft className="w-4 h-4" /> Quay lại làm việc
                </>
              ) : (
                <>
                  <Settings2 className="w-4 h-4" /> Hồ sơ & Harness
                </>
              )}
            </Button>
          ) : undefined
        }
      />

      <div className="border-b border-line bg-surface px-4 sm:px-6 py-2.5">
        <div className="max-w-[1440px] mx-auto">
          {showSettings && canManage ? (
            <TabNav
              value={settingsTab}
              onChange={setSettingsTab}
              items={[
                { key: 'harness', label: 'Hồ sơ & System Harness' },
                { key: 'playbook', label: 'Vai trò, Skill & Lệnh tắt' },
                { key: 'rules', label: 'Bộ luật & Mẫu văn bản' },
              ]}
            />
          ) : (
            <TabNav
              value={flow}
              onChange={setFlow}
              items={[
                { key: 'audit', label: '1. Soát lỗi bảng tính' },
                { key: 'solve', label: '2. Chỉnh số & Xuất hồ sơ' },
              ]}
            />
          )}
        </div>
      </div>

      <div className="px-4 sm:px-6 py-5 max-w-[1440px] mx-auto">
        <div className={showSettings && canManage ? 'hidden' : ''}>
          <SheetOpsIntentBar cfg={cfg} harness={harness} onSelectFlow={setFlow} />
          <div className={flow === 'audit' ? '' : 'hidden'}>
            <SheetOpsAuditTab cfg={cfg} tenantCfg={tenantCfg} />
          </div>
          <div className={flow === 'solve' ? '' : 'hidden'}>
            <SheetOpsSolveTab cfg={cfg} tenantCfg={tenantCfg} docxTemplates={docxTemplates} />
          </div>
        </div>

        {showSettings && canManage && (
          <div>
            {settingsTab === 'harness' ? (
              <SheetOpsHarnessPanel
                cfg={cfg}
                tenantCfg={tenantCfg}
                onRefresh={() => void profilesQuery.refetch()}
              />
            ) : settingsTab === 'playbook' ? (
              <SheetOpsPlaybookTab
                cfg={cfg}
                harness={harness}
                onRefresh={() => void harnessQuery.refetch()}
              />
            ) : (
              <SheetOpsRulesTab
                cfg={cfg}
                ruleProfiles={ruleProfiles}
                ruleLabels={ruleLabels}
                docxTemplates={docxTemplates}
                onRefresh={() => void profilesQuery.refetch()}
              />
            )}
          </div>
        )}
      </div>
    </div>
  )
}
