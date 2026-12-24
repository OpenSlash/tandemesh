import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { api } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { compactId } from '../lib/utils'
import { TaskStatusBadge } from '../components/status'
import { TaskSourceIcon } from '../components/provider-icon'
import { Ago } from '../components/ago'
import { TaskExecutionState } from '../components/task-execution'
import { TaskTypeIcon } from '../components/task-type-icon'
import { WorkspaceFilter } from '../components/workspace-filter'
import { MyTaskTabs } from '../components/my-task-tabs'
import { InboxTabs } from '../components/page-tabs'
import { usePagedList } from '../lib/use-paged'
import { Button } from '../components/ui/button'
import { Badge } from '../components/ui/badge'
import { Segmented } from '../components/ui/segmented'
import { Table, TableBody, TableCell, TableFrame, TableHead, TableHeader, TableRow } from '../components/ui/table'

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
      <InboxTabs />
      <div className="flex items-start justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">{t('nav.myWork')}</h1>
          <p className="mt-0.5 text-sm text-muted">
            {t('myTasks.assignedTo')} <span className="text-fg">{name || t('common.you')}</span>{' '}
            {scope === 'all'
              ? t('myTasks.acrossWorkspaces')
              : t('myTasks.inWorkspace', { workspace: workspaceName ?? t('page.workspace') })}
          </p>
        </div>
        <WorkspaceFilter />
      </div>

      <MyTaskTabs current="assigned" />

      <Segmented
        className="mt-3"
        value={view}
        onChange={setView}
        options={(
          [
            { value: 'active', name: t('myTasks.active'), count: countOf(active) },
            { value: 'all', name: t('myTasks.all'), count: countOf(all) },
          ] as const
        ).map(({ value, name, count }) => ({ value, label: <>{name} <span className="ml-1 text-xs text-muted">{count}</span></> }))}
      />

      {isLoading && <p className="mt-6 text-sm text-muted">{t('common.loading')}</p>}

      <TableFrame className="mt-4">
        <Table className="min-w-[640px]">
          <colgroup>
            <col />
            <col className="w-[104px]" />
            <col className="w-[180px]" />
            <col className="w-[160px]" />
          </colgroup>
          <TableHeader>
            <TableRow>
              <TableHead>{t('tasks.colTask')}</TableHead>
              <TableHead>{t('common.status')}</TableHead>
              <TableHead>{t('tasks.colExecution')}</TableHead>
              <TableHead>{t('common.updated')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {visible.map((task) => (
              <TableRow key={task.id}>
                <TableCell>
                  <Link to={`/tasks/${task.id}`} className="flex min-w-0 items-center gap-2 hover:text-accent2" title={task.title}>
                    <TaskTypeIcon task={task} />
                    <TaskSourceIcon provider={task.provider} local={task.origin === 'local'} />
                    <span className="truncate">{task.title || compactId(task.id, 10)}</span>
                    {rowWorkspace(task.workspaceId) && <Badge>{rowWorkspace(task.workspaceId)}</Badge>}
                  </Link>
                </TableCell>
                <TableCell>
                  <TaskStatusBadge status={task.status} />
                </TableCell>
                <TableCell className="text-muted">
                  <TaskExecutionState task={task} />
                </TableCell>
                <TableCell className="text-sm text-muted">
                  <Ago at={task.updatedAt} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        {!isLoading && visible.length === 0 && (
          <p className="px-3 py-12 text-center text-sm text-muted">
            {view === 'active' ? t('myTasks.emptyActive') : t('myTasks.empty')}
          </p>
        )}
      </TableFrame>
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
