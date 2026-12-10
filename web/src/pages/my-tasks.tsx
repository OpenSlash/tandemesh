import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { api } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { cn, compactId } from '../lib/utils'
import { TaskStatusBadge } from '../components/status'
import { TaskSourceIcon } from '../components/provider-icon'
import { TaskTypeIcon } from '../components/task-type-icon'
import { WorkspaceFilter } from '../components/workspace-filter'
import { MyWorkTabs } from '../components/my-work-tabs'
import { usePagedList } from '../lib/use-paged'
import { Button } from '../components/ui/button'

export default function MyTasksPage() {
  const { t } = useI18n()
  const { workspaces } = useWorkspace()
  const [searchParams] = useSearchParams()
  const scope = searchParams.get('workspace') || 'all'
  const [view, setView] = useState<'active' | 'all'>('active')
  const { data: me } = useQuery({ queryKey: ['me'], queryFn: () => api.me() })
  const name = me?.name ?? ''

  const paged = (status?: string) => (cursor?: string) =>
    name ? api.tasks({ workspace: scope, member: name, status, cursor }) : Promise.resolve({ items: [] })
  const all = usePagedList(['my-tasks', scope, name], paged())
  const active = usePagedList(['my-tasks', scope, name, 'active'], paged('active'))
  const shown = view === 'active' ? active : all
  const visible = shown.items
  const isLoading = shown.isLoading
  const countOf = (list: typeof all) => (list.hasMore ? `${list.items.length}+` : String(list.items.length))
  const workspaceName = workspaces.find((workspace) => workspace.id === scope)?.name
  // Across workspaces, each row says whose task it is.
  const rowWorkspace = (id: string) =>
    scope === 'all' && workspaces.length > 1 ? workspaces.find((workspace) => workspace.id === id)?.name : undefined

  return (
    <div className="px-6 py-5">
      <MyWorkTabs current="assigned" />
      <div className="flex items-start justify-between gap-3">
        <div>
          <h1 className="text-[18px] font-semibold tracking-tight">{t('page.myTasks')}</h1>
          <p className="mt-0.5 text-[12px] text-muted">
            {t('myTasks.assignedTo')} <span className="text-fg">{name || t('common.you')}</span>{' '}
            {scope === 'all'
              ? t('myTasks.acrossWorkspaces')
              : t('myTasks.inWorkspace', { workspace: workspaceName ?? t('page.workspace') })}
          </p>
        </div>
        <WorkspaceFilter />
      </div>

      <div className="mt-3 flex items-center gap-1 border-b border-line">
        {(
          [
            { value: 'active', label: t('myTasks.active'), count: countOf(active) },
            { value: 'all', label: t('myTasks.all'), count: countOf(all) },
          ] as const
        ).map((tab) => (
          <button
            key={tab.value}
            onClick={() => setView(tab.value)}
            className={cn(
              '-mb-px flex items-center gap-1.5 border-b-2 px-2 pb-2 text-[12px]',
              view === tab.value
                ? 'border-accent2 text-fg'
                : 'border-transparent text-muted hover:text-fg',
            )}
          >
            {tab.label}
            <span className="rounded bg-panel2 px-1 text-[10px] text-muted">{tab.count}</span>
          </button>
        ))}
      </div>

      {isLoading && <p className="mt-6 text-[12px] text-muted">{t('common.loading')}</p>}

      <div className="mt-4 overflow-x-auto rounded-lg border border-line">
        <table className="w-full min-w-[640px] table-fixed text-left">
          <colgroup>
            <col />
            <col className="w-[104px]" />
            <col className="w-[180px]" />
            <col className="w-[160px]" />
          </colgroup>
          <thead>
            <tr className="bg-panel/80 text-[11px] uppercase tracking-wider text-muted/80">
              <th className="px-3 py-2 font-medium">{t('tasks.colTask')}</th>
              <th className="px-3 py-2 font-medium">{t('common.status')}</th>
              <th className="px-3 py-2 font-medium">{t('tasks.colAgents')}</th>
              <th className="px-3 py-2 font-medium">{t('common.updated')}</th>
            </tr>
          </thead>
          <tbody>
            {visible.map((task) => (
              <tr key={task.id} className="border-t border-line text-[12.5px] hover:bg-panel/40">
                <td className="px-3 py-2">
                  <Link to={`/tasks/${task.id}`} className="flex min-w-0 items-center gap-2 hover:text-accent2" title={task.title}>
                    <TaskTypeIcon task={task} />
                    <TaskSourceIcon provider={task.provider} local={task.origin === 'local'} />
                    <span className="truncate">{task.title || compactId(task.id, 10)}</span>
                    {rowWorkspace(task.workspaceId) && <span className="shrink-0 rounded bg-panel2 px-1.5 py-0.5 text-[10.5px] text-muted">{rowWorkspace(task.workspaceId)}</span>}
                  </Link>
                </td>
                <td className="px-3 py-2">
                  <TaskStatusBadge status={task.status} />
                </td>
                <td className="px-3 py-2 text-muted">
                  {t('tasks.runsSummaryShort', {
                    succeeded: task.succeededRuns,
                    active: task.activeRuns,
                  })}
                </td>
                <td className="px-3 py-2 text-[11.5px] text-muted">
                  {new Date(task.updatedAt).toLocaleString()}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!isLoading && visible.length === 0 && (
          <p className="px-3 py-12 text-center text-[12px] text-muted">
            {view === 'active' ? t('myTasks.emptyActive') : t('myTasks.empty')}
          </p>
        )}
      </div>
      {shown.hasMore && (
        <div className="mt-3 flex justify-center">
          <Button size="sm" onClick={shown.loadMore} disabled={shown.loadingMore}>
            {shown.loadingMore ? t('common.loading') : t('common.loadMore')}
          </Button>
        </div>
      )}
    </div>
  )
}
