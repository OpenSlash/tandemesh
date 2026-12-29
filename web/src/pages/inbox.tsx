import { useI18n } from '../lib/i18n'
import { useEffect, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCheck, Inbox, Trash2, UserRound } from 'lucide-react'
import { api, type Task } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { cn, compactId, shortWorkId } from '../lib/utils'
import { WorkspaceFilter } from '../components/workspace-filter'
import { Ago } from '../components/ago'
import { MyTaskTabs, TRIAGE_TABS } from '../components/my-task-tabs'
import { InboxTabs } from '../components/page-tabs'
import { usePagedList } from '../lib/use-paged'
import { Checkbox } from '../components/ui/checkbox'
import { Badge } from '../components/ui/badge'
import { Button } from '../components/ui/button'
import { KeyHints } from '../components/ui/kbd'
import { CURRENT_ROW, useListKeys } from '../lib/list-keys'
import { showToast } from '../lib/toast'

type Triage = 'inbox' | 'later' | 'cleared'

export default function InboxPage() {
  const { t } = useI18n()
  const { workspaces } = useWorkspace()
  const [searchParams] = useSearchParams()
  const scope = searchParams.get('workspace') || 'all'
  const qc = useQueryClient()
  const navigate = useNavigate()
  const tab = (TRIAGE_TABS.find((entry) => entry.value === searchParams.get('tab'))?.value ?? 'inbox') as Triage
  const [onlyMine, setOnlyMine] = useState(true)

  const { data: me } = useQuery({ queryKey: ['me'], queryFn: () => api.me() })
  // The tab and "only mine" filter in the query, so pages stay full and the
  // tab counts cover every task, not just the loaded ones.
  const member = onlyMine ? me?.name || 'me' : undefined
  const { items, isLoading, hasMore, loadingMore, loadMore } = usePagedList(
    ['inbox-tasks', scope, tab, member ?? ''],
    (cursor) => api.tasks({ workspace: scope, inbox: tab, member, cursor }),
    { refetchInterval: 30000 },
  )
  const { data: counts } = useQuery({
    queryKey: ['inbox-tasks', scope, 'counts', member ?? ''],
    queryFn: () => api.inboxCounts(scope, member),
    refetchInterval: 30000,
  })
  const count = (state: string) => counts?.counts[state as 'inbox' | 'later' | 'cleared'] ?? 0
  const currentTab = TRIAGE_TABS.find((entry) => entry.value === tab)
  const workspaceName = workspaces.find((workspace) => workspace.id === scope)?.name
  // Across workspaces, each row says whose task it is.
  const rowWorkspace = (id: string) =>
    scope === 'all' && workspaces.length > 1 ? workspaces.find((workspace) => workspace.id === id)?.name : undefined

  const refresh = () => qc.invalidateQueries({ queryKey: ['inbox-tasks'] })
  const moved = (state: Triage, count: number, undo: () => Promise<unknown>) =>
    showToast({ text: t(`toast.moved.${state}`, { count }), undo: () => undo().then(refresh) })
  const move = useMutation({
    mutationFn: ({ id, state }: { id: string; state: Triage }) => api.setTaskInbox(id, state),
    onSuccess: (_, { id, state }) => {
      void refresh()
      moved(state, 1, () => api.setTaskInbox(id, tab))
    },
  })
  const read = useMutation({ mutationFn: (id: string) => api.markTaskRead(id) })
  const [selected, setSelected] = useState<Set<string>>(new Set())
  useEffect(() => setSelected(new Set()), [tab, scope, onlyMine])
  const batch = useMutation({
    mutationFn: (body: Parameters<typeof api.batchTaskInbox>[0]) => api.batchTaskInbox(body),
    onSuccess: (_, { ids, state }) => {
      setSelected(new Set())
      void refresh()
      // Clearing by filter does not say which tasks it took, so it cannot be undone here.
      if (ids && state) moved(state, ids.length, () => api.batchTaskInbox({ ids, state: tab }))
    },
  })
  const selectedIds = items.filter((task) => selected.has(task.id)).map((task) => task.id)
  const allSelected = items.length > 0 && selectedIds.length === items.length
  const toggle = (id: string) =>
    setSelected((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  const openTask = (task: Task) => {
    if (!task.inboxReadAt) read.mutate(task.id)
  }
  const row = useListKeys(items.map((task) => task.id), {
    open: (id) => {
      const task = items.find((one) => one.id === id)
      if (task) openTask(task)
      navigate(`/tasks/${id}`)
    },
    leave: {
      e: tab === 'cleared' ? undefined : (id) => move.mutate({ id, state: 'cleared' }),
      h: tab === 'later' ? undefined : (id) => move.mutate({ id, state: 'later' }),
    },
  })
  const unreadIds = items.filter((task) => !task.inboxReadAt).map((task) => task.id)
  const closedCount = items.filter((task) => task.status === 'done' || task.status === 'cancelled').length

  return (
    <div className="px-6 py-5">
      <InboxTabs />
      <div className="flex items-start justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">{t('nav.myWork')}</h1>
          <p className="mt-0.5 text-sm text-muted">
            {scope === 'all'
              ? t('inbox.subtitle')
              : t('inbox.subtitleWorkspace', { workspace: workspaceName ?? t('page.workspace') })}
          </p>
        </div>
        <div className="flex items-center gap-1.5">
          <WorkspaceFilter />
          <Button
            size="sm"
            variant="outline"
            aria-pressed={onlyMine}
            onClick={() => setOnlyMine((value) => !value)}
            className={cn('px-2 text-sm font-normal', onlyMine && 'border-accent/60 bg-panel2 text-fg')}
          >
            <UserRound className="h-3.5 w-3.5" />
            {t('inbox.onlyMine')}
          </Button>
        </div>
      </div>

      <MyTaskTabs current={tab} count={count} />

      {items.length > 0 && (
        <div className="mt-2 flex flex-wrap items-center gap-2 px-1 py-1.5">
          <Checkbox
            aria-label={t('inbox.selectAll')}
            checked={allSelected}
            onChange={() => setSelected(allSelected ? new Set() : new Set(items.map((task) => task.id)))}
          />
          {selectedIds.length > 0 ? (
            <>
              <span className="text-sm text-fg">{t('inbox.selected', { count: selectedIds.length })}</span>
              <Button size="sm" variant="outline" className="px-2 text-xs font-normal" disabled={batch.isPending} onClick={() => batch.mutate({ ids: selectedIds, read: true })}>
                <CheckCheck className="h-3.5 w-3.5" /> {t('inbox.markRead')}
              </Button>
              {tab !== 'later' && (
                <Button size="sm" variant="outline" className="px-2 text-xs font-normal" disabled={batch.isPending} onClick={() => batch.mutate({ ids: selectedIds, state: 'later' })}>
                  {t('inbox.actionLater')}
                </Button>
              )}
              {tab !== 'cleared' && (
                <Button size="sm" variant="outline" className="px-2 text-xs font-normal" disabled={batch.isPending} onClick={() => batch.mutate({ ids: selectedIds, state: 'cleared' })}>
                  {t('inbox.actionClear')}
                </Button>
              )}
              {tab !== 'inbox' && (
                <Button size="sm" variant="outline" className="px-2 text-xs font-normal" disabled={batch.isPending} onClick={() => batch.mutate({ ids: selectedIds, state: 'inbox' })}>
                  {t('inbox.actionRestore')}
                </Button>
              )}
              <Button size="xs" variant="ghost" onClick={() => setSelected(new Set())}>
                {t('inbox.clearSelection')}
              </Button>
            </>
          ) : (
            <>
              <span className="text-sm text-muted">{t('inbox.selectHint')}</span>
              <div className="ml-auto flex items-center gap-2">
                {unreadIds.length > 0 && (
                  <Button size="sm" variant="outline" className="px-2 text-xs font-normal" disabled={batch.isPending} onClick={() => batch.mutate({ ids: unreadIds, read: true })}>
                    <CheckCheck className="h-3.5 w-3.5" /> {t('inbox.markAllRead')}
                  </Button>
                )}
                {tab !== 'cleared' && (closedCount > 0 || hasMore) && (
                  <Button
                    size="sm"
                    variant="outline"
                    className="px-2 text-xs font-normal"
                    disabled={batch.isPending}
                    title={t('inbox.clearClosedHint')}
                    onClick={() => batch.mutate({ closed: true, workspace: scope, member, from: tab, state: 'cleared' })}
                  >
                    <Trash2 className="h-3.5 w-3.5" /> {t('inbox.clearClosed')}
                  </Button>
                )}
              </div>
            </>
          )}
          {batch.error && <span className="text-xs text-err">{batch.error.message}</span>}
        </div>
      )}

      {isLoading && <p className="mt-6 text-sm text-muted">{t('common.loading')}</p>}

      <div className="mt-2">
        {items.map((task) => (
          <InboxRow
            key={task.id}
            task={task}
            workspace={rowWorkspace(task.workspaceId)}
            selected={selected.has(task.id)}
            selecting={selected.size > 0}
            onToggle={() => toggle(task.id)}
            onOpen={() => openTask(task)}
            row={row(task.id)}
            onMove={(state) => move.mutate({ id: task.id, state })}
          />
        ))}
        {!isLoading && items.length === 0 && (
          <p className="py-12 text-center text-sm text-muted">
            {onlyMine
              ? t('inbox.emptyMine')
              : t('inbox.empty', {
                  tab: currentTab ? t(currentTab.labelKey).toLowerCase() : '',
                })}
          </p>
        )}
        {items.length > 0 && (
          <KeyHints
            keys={[
              ['J K', t('keys.move')],
              ['↵', t('keys.open')],
              ...(tab === 'cleared' ? [] : [['E', t('inbox.actionClear')] as const]),
              ...(tab === 'later' ? [] : [['H', t('inbox.actionLater')] as const]),
            ]}
          />
        )}
        {hasMore && (
          <div className="mt-3 flex justify-center">
            <Button size="sm" variant="outline" className="px-2 text-xs font-normal" disabled={loadingMore} onClick={loadMore}>
              {loadingMore ? t('common.loading') : t('common.loadMore')}
            </Button>
          </div>
        )}
      </div>
    </div>
  )
}

function InboxRow({
  task,
  workspace,
  selected,
  selecting,
  onToggle,
  onOpen,
  onMove,
  row,
}: {
  task: Task
  workspace?: string
  selected: boolean
  selecting: boolean
  onToggle: () => void
  onOpen: () => void
  onMove: (state: Triage) => void
  row: ReturnType<ReturnType<typeof useListKeys>>
}) {
  const { t } = useI18n()
  const unread = !task.inboxReadAt && task.inboxState === 'inbox'
  return (
    <div {...row} className={cn('group flex items-center gap-3 border-b border-line px-1 py-2.5', CURRENT_ROW, selected && 'bg-panel2/60')}>
      <Checkbox
        aria-label={task.title}
        checked={selected}
        onChange={onToggle}
        className={cn('shrink-0', selecting || selected ? 'opacity-100' : 'opacity-0 focus-visible:opacity-100 group-hover:opacity-100')}
      />
      <span
        className={cn(
          'h-1.5 w-1.5 shrink-0 rounded-full',
          unread ? 'bg-accent' : 'bg-transparent',
        )}
      />
      <Link
        to={`/tasks/${task.id}`}
        onClick={onOpen}
        className="flex min-w-0 flex-1 items-center gap-2"
      >
        <Inbox className="h-3.5 w-3.5 shrink-0 text-muted" />
        <span className="truncate text-base">{task.title || compactId(task.id, 10)}</span>
        {workspace && <Badge>{workspace}</Badge>}
        <span className="shrink-0 font-mono text-xs text-muted">
          {task.provider}
          {shortWorkId(task.workId) && <> · <span title={task.workId}>{shortWorkId(task.workId)}</span></>}
        </span>
        {task.readyToClose && (
          <Badge variant="ok">
            {t('common.ready')}
          </Badge>
        )}
      </Link>
      <span className="hidden shrink-0 text-xs text-muted sm:block">
        <Ago at={task.updatedAt} />
      </span>
      <div className="-my-1 flex shrink-0 items-center gap-1 opacity-0 transition-opacity focus-within:opacity-100 group-hover:opacity-100">
        {task.inboxState !== 'later' && (
          <Button size="xs" variant="ghost" onClick={() => onMove('later')}>
            {t('inbox.actionLater')}
          </Button>
        )}
        {task.inboxState !== 'cleared' ? (
          <Button size="xs" variant="ghost" onClick={() => onMove('cleared')}>
            {t('inbox.actionClear')}
          </Button>
        ) : (
          <Button size="xs" variant="ghost" onClick={() => onMove('inbox')}>
            {t('inbox.actionRestore')}
          </Button>
        )}
      </div>
    </div>
  )
}
