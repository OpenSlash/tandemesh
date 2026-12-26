import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import { ArrowLeft, Plus, TerminalSquare } from 'lucide-react'
import { api, type AgentSession } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { usePagedList } from '../lib/use-paged'
import { useWorkspace } from '../lib/workspace'
import { AgentRuntimeIcon } from '../components/agent-name'
import { statusLabel } from '../components/status'
import { Button } from '../components/ui/button'

export default function AgentDetailPage() {
  const { id = '' } = useParams()
  const { t } = useI18n()
  const { data: agentsData } = useQuery({ queryKey: ['agents', 'all'], queryFn: () => api.agents('all') })
  const agent = (agentsData?.items ?? []).find((item) => item.id === id)
  const sessionPages = usePagedList(
    ['agent-executions', id],
    (cursor) =>
      api.sessions('all', undefined, undefined, id, { cursor }).then((page) => ({ items: page.sessions, nextCursor: page.nextCursor })),
    { refetchInterval: 5000 },
  )
  const executions: AgentSession[] = sessionPages.items
  const navigate = useNavigate()
  const { workspaceId } = useWorkspace()
  const open = useMutation({
    mutationFn: (workspace: string) => api.createSession({ workspaceId: workspace, agentId: id, mode: 'chat' }),
    onSuccess: (session) => navigate(`/sessions/${session.id}`),
  })

  if (!agent) {
    return <div className="flex h-full items-center justify-center text-sm text-muted">{t('common.loading')}</div>
  }

  // The one that is open when the agent works there, as its folder and rules apply.
  const homes = agent.workspaceIds?.length ? agent.workspaceIds : [agent.workspaceId]
  const home = homes.includes(workspaceId) ? workspaceId : homes[0]

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex items-center gap-2 border-b border-line px-4 py-3">
        <Link to="/agents" className="text-muted hover:text-fg" aria-label={t('common.back')}>
          <ArrowLeft className="h-4 w-4" />
        </Link>
        <AgentRuntimeIcon id={agent.id} className="h-4 w-4" />
        <div className="min-w-0">
          <h1 className="truncate text-lg font-semibold">{agent.name}</h1>
          <p className="truncate text-xs text-muted">
            {agent.backend} · {agent.model || 'default'} · {t('agent.tabExecutions')}
          </p>
        </div>
        <Link to="/conversations" className="ml-auto text-xs text-muted hover:text-fg">
          {t('live.conversationsTitle')} →
        </Link>
        {!agent.role && (
          <Button size="sm" variant="primary" disabled={open.isPending} onClick={() => open.mutate(home)}>
            <Plus className="h-3.5 w-3.5" /> {t('agent.newSession')}
          </Button>
        )}
      </div>
      {open.error && <p className="border-b border-line px-4 py-2 text-sm text-err">{t('agent.newSessionFailed')}: {errorMessage(open.error)}</p>}

      <div className="min-h-0 flex-1 overflow-y-auto p-4">
        <div className="mx-auto max-w-3xl">
          {executions.map((session) => (
            <Link
              key={session.id}
              to={`/sessions/${session.id}`}
              className="mb-2 flex items-center gap-3 rounded-lg border border-line bg-panel/40 px-3 py-2.5 hover:bg-panel2/50"
            >
              <TerminalSquare className="h-4 w-4 text-muted" />
              <span className="min-w-0 flex-1">
                <span className="block truncate text-base">{session.title || session.id}</span>
                <span className="block text-xs text-muted">
                  {statusLabel(t, session.lastRunStatus || session.status)}
                </span>
              </span>
            </Link>
          ))}
          {executions.length === 0 && <p className="text-sm text-muted">{t('agent.noExecutions')}</p>}
          {sessionPages.hasMore && (
            <Button
              size="sm"
              variant="ghost"
              className="mt-1 w-full text-sm font-normal"
              disabled={sessionPages.loadingMore}
              onClick={sessionPages.loadMore}
            >
              {sessionPages.loadingMore ? t('common.loading') : t('common.loadMore')}
            </Button>
          )}
        </div>
      </div>
    </div>
  )
}
