import { Bot, ChevronRight, FolderKanban } from 'lucide-react'
import { Link } from 'react-router-dom'
import { AgentsStudioPanel } from '../components/AgentsStudioPanel'
import { PageHeader } from '../components/ui/PageHeader'
import { useSessionStore } from '../store/session'

export function BotsPage() {
  const workspaceHint = useSessionStore((s) => s.workspaceHint)

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <div className="px-4 sm:px-6 pt-3 pb-1 border-b border-line bg-surface flex items-center gap-1.5 text-xs text-ink-muted">
        <Link to="/workspaces" className="inline-flex items-center gap-1 hover:text-ink transition-colors">
          <FolderKanban className="h-3.5 w-3.5" />
          Workspaces
        </Link>
        {workspaceHint && (
          <>
            <ChevronRight className="h-3.5 w-3.5 text-ink-subtle" />
            <Link
              to={`/workspaces/${encodeURIComponent(workspaceHint)}`}
              className="font-mono hover:text-ink transition-colors"
            >
              {workspaceHint}
            </Link>
          </>
        )}
        <ChevronRight className="h-3.5 w-3.5 text-ink-subtle" />
        <span className="font-medium text-ink">Bot Studio</span>
      </div>

      <PageHeader
        icon={Bot}
        title="Bot Studio"
        subtitle="Khởi tạo, gắn nguồn dữ liệu thật, khóa Harness và xuất API Key cho từng Bot trong Workspace."
      />
      <div className="flex-1 overflow-y-auto p-4 sm:p-6">
        <div className="max-w-6xl mx-auto">
          <AgentsStudioPanel />
        </div>
      </div>
    </div>
  )
}
