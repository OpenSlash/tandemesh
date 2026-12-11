import { Link, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { ArrowLeft, TerminalSquare } from 'lucide-react'
import { api, type AgentSession } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { usePagedList } from '../lib/use-paged'
import { AgentRuntimeIcon } from '../components/agent-name'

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

  if (!agent) {
    return <div className="flex h-full items-center justify-center text-[12px] text-muted">{t('common.loading')}</div>
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex items-center gap-2 border-b border-line px-4 py-3">
        <Link to="/agents" className="text-muted hover:text-fg" aria-label={t('common.back')}>
          <ArrowLeft className="h-4 w-4" />
        </Link>
        <AgentRuntimeIcon id={agent.id} className="h-4 w-4" />
        <div className="min-w-0">
          <h1 className="truncate text-[15px] font-semibold">{agent.name}</h1>
          <p className="truncate text-[10.5px] text-muted">
            {agent.backend} · {agent.model || 'default'} · {t('agent.tabExecutions')}
          </p>
        </div>
        <Link to="/conversations" className="ml-auto text-[11px] text-muted hover:text-fg">
          {t('live.conversationsTitle')} →
        </Link>
      </div>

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
                <span className="block truncate text-[12.5px]">{session.title || session.id}</span>
                <span className="block text-[10.5px] text-muted">
                  {session.mode} · {session.lastRunStatus || session.status}
                </span>
              </span>
            </Link>
          ))}
          {executions.length === 0 && <p className="text-[12px] text-muted">{t('agent.noExecutions')}</p>}
          {sessionPages.hasMore && (
            <button
              className="mt-1 w-full rounded-md px-2 py-1.5 text-[11.5px] text-muted hover:bg-panel2 hover:text-fg disabled:opacity-40"
              disabled={sessionPages.loadingMore}
              onClick={sessionPages.loadMore}
            >
              {sessionPages.loadingMore ? t('common.loading') : t('common.loadMore')}
            </button>
          )}
        </div>
      </div>
    </div>
  )
}
