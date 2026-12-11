import { useI18n } from '../lib/i18n'
import { useEffect, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronDown, ChevronRight, CircleDot, Columns3, GitPullRequest, LayoutList, ListTodo, Maximize2, Pencil, Plus, Trash2, Zap } from 'lucide-react'
import { AgentIcon, registryIdsByBackend } from '../components/agent-icon'
import { ProviderIcon, TaskSourceIcon } from '../components/provider-icon'
import { PullRequestPanel } from '../components/pull-request-panel'
import { TaskActivity } from '../components/task-activity'
import { TaskTypeIcon } from '../components/task-type-icon'
import { api, type Task } from '../lib/api'
import { ExecutorSelect } from '../components/executor-select'
import { useWorkspace } from '../lib/workspace'
import { usePagedList } from '../lib/use-paged'
import { cn, compactId } from '../lib/utils'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { Dialog, DialogContent } from '../components/ui/dialog'
import { TaskStatusBadge, taskStatusDot } from '../components/status'
import { Markdown } from '../components/markdown'
import { PendingDecision } from '../components/task-execution-panel'
import { Picker, Select } from '../components/ui/select'
import { Checkbox } from '../components/ui/checkbox'
import { Textarea } from '../components/ui/textarea'
import { Drawer } from '../components/ui/drawer'
import { useAgentName } from '../lib/agent-label'
import { providerName } from '../lib/errors'

// The choice in the views dropdown that saves a new one; ids never look like it.
const NEW_VIEW = '+'

const ICON = 'h-3.5 w-3.5 shrink-0'

/** A source's icon: its platform's, or what a task made here came from. */
function sourceIcon(source: string) {
  if (!source) return null
  if (source === 'automation') return <Zap className={ICON} />
  if (source === 'local' || source === 'manual') return <ListTodo className={ICON} />
  return <ProviderIcon id={source} className={ICON} />
}

function typeIcon(type: string) {
  if (type === 'issue') return <CircleDot className={ICON} />
  return type === 'pull_request' ? <GitPullRequest className={ICON} /> : null
}

const TABS = [
  { value: '', labelKey: 'common.all' },
  { value: 'open', labelKey: 'status.open' },
  { value: 'in_progress', labelKey: 'status.in_progress' },
  { value: 'done', labelKey: 'status.done' },
  { value: 'cancelled', labelKey: 'status.cancelled' },
]

const COLUMNS = [
  { status: 'open', labelKey: 'status.open' },
  { status: 'in_progress', labelKey: 'status.in_progress' },
  { status: 'done', labelKey: 'status.done' },
  { status: 'cancelled', labelKey: 'status.cancelled' },
]

export default function TasksPage() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const { workspaceId, workspaces } = useWorkspace()
  const [searchParams] = useSearchParams()
  const scope = searchParams.get('scope') === 'all' ? 'all' : workspaceId
  const allScope = scope === 'all'
  const [status, setStatus] = useState('')
  const [view, setView] = useState<'list' | 'board'>('list')
  const [dragId, setDragId] = useState('')
  const [label, setLabel] = useState('')
  const [agent, setAgent] = useState('')
  const [iteration, setIteration] = useState('')
  const [unassigned, setUnassigned] = useState(false)
  const [provider, setProvider] = useState('')
  const [type, setType] = useState('')
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})
  const [drawerId, setDrawerId] = useState('')
  const [activeView, setActiveView] = useState('')
  const [saveOpen, setSaveOpen] = useState(false)
  const [viewName, setViewName] = useState('')
  const [renameOpen, setRenameOpen] = useState(false)
  const [renameName, setRenameName] = useState('')
  const [createOpen, setCreateOpen] = useState(false)
  const [newTitle, setNewTitle] = useState('')
  const [newBody, setNewBody] = useState('')
  const [newLabels, setNewLabels] = useState('')
  const [newWorkspace, setNewWorkspace] = useState('')
  const createTask = useMutation({
    mutationFn: () => api.createTask({ title: newTitle.trim(), body: newBody, workspaceId: (allScope && newWorkspace) || workspaceId, labels: newLabels.split(/[,，]/).map((v) => v.trim()).filter(Boolean) }),
    onSuccess: (task) => {
      setCreateOpen(false)
      setNewTitle('')
      setNewBody('')
      setNewLabels('')
      setNewWorkspace('')
      qc.invalidateQueries({ queryKey: ['tasks'] })
      navigate(`/tasks/${task.id}`)
    },
  })

  const { data: viewsData } = useQuery({
    queryKey: ['views', workspaceId],
    queryFn: () => api.savedViews(workspaceId),
  })
  const views = viewsData?.items ?? []
  const saveView = useMutation({
    mutationFn: () =>
      api.createSavedView(workspaceId, {
        name: viewName,
        filters: { status, label, agent, iteration, type },
      }),
    onSuccess: (v) => {
      setSaveOpen(false)
      setViewName('')
      setActiveView(v.id)
      qc.invalidateQueries({ queryKey: ['views', workspaceId] })
    },
  })
  const renameView = useMutation({
    mutationFn: () => api.renameSavedView(workspaceId, activeView, renameName),
    onSuccess: () => {
      setRenameOpen(false)
      qc.invalidateQueries({ queryKey: ['views', workspaceId] })
    },
  })
  const deleteView = useMutation({
    mutationFn: () => api.deleteSavedView(workspaceId, activeView),
    onSuccess: () => {
      setActiveView('')
      qc.invalidateQueries({ queryKey: ['views', workspaceId] })
    },
  })

  const applyView = (id: string) => {
    setActiveView(id)
    const view = views.find((v) => v.id === id)
    if (id && !view) return
    // No view is every task, so what a view does not hold goes too.
    if (!view) {
      setProvider('')
      setUnassigned(false)
    }
    setStatus(view?.filters.status ?? '')
    setLabel(view?.filters.label ?? '')
    setAgent(view?.filters.agent ?? '')
    setIteration(view?.filters.iteration ?? '')
    setType(view?.filters.type ?? '')
  }

  const { data: iterationsData } = useQuery({
    queryKey: ['iterations', workspaceId],
    queryFn: () => api.iterations(workspaceId),
  })
  const iterations = iterationsData?.items ?? []

  const effectiveStatus = view === 'board' ? '' : status
  const { items, isLoading, error, hasMore, loadingMore, loadMore } = usePagedList(
    ['tasks', 'paged', scope, effectiveStatus, label, agent, iteration, unassigned, provider, type],
    (cursor) =>
      api.tasks({
        workspace: scope,
        status: effectiveStatus || undefined,
        label: label || undefined,
        agent: agent || undefined,
        iteration: iteration || undefined,
        unassigned: unassigned || undefined,
        provider: provider || undefined,
        type: type || undefined,
        cursor,
      }),
    { refetchInterval: 5000 },
  )
  const { data: connectionsData } = useQuery({
    queryKey: ['connections', scope],
    queryFn: () => api.connections(scope === 'all' ? workspaceId : scope),
  })
  const connectedSources = new Set((connectionsData?.items ?? []).map((c) => c.provider))
  const sourceSet = new Set<string>(connectedSources)
  sourceSet.add('local')
  for (const item of items) {
    if (item.provider === 'manual' || item.provider === 'automation') sourceSet.add(item.provider)
  }
  const sources = Array.from(sourceSet)
  const { data: agentsData } = useQuery({
    queryKey: ['agents', scope],
    queryFn: () => api.agents(scope),
  })
  const { data: providersData } = useQuery({ queryKey: ['providers'], queryFn: api.providers })
  const sourceName = (source: string) =>
    source === 'local'
      ? t('tasks.typeLocal')
      : source === 'automation'
        ? t('tasks.sourceAutomation')
        : source === 'manual'
          ? t('tasks.sourceManual')
          : (providersData?.items.find((p) => p.id === source)?.name ?? providerName(source))
  const { data: catalogData } = useQuery({ queryKey: ['runtimes'], queryFn: api.runtimes })
  const { data: machinesData } = useQuery({ queryKey: ['machines'], queryFn: api.machines })
  const registryIds = registryIdsByBackend(catalogData?.items ?? [], machinesData?.items ?? [])
  const agentIcon = (id: string) => {
    const backend = agentsData?.items.find((a) => a.id === id)?.backend
    return backend && <AgentIcon registryId={registryIds.get(backend)} name={backend} className="h-3.5 w-3.5" />
  }
  const { data: groupsData } = useQuery({
    queryKey: ['groups', scope],
    queryFn: () => api.groups(scope),
  })
  const agentName = useAgentName()
  const groupNames: Record<string, string> = {}
  for (const g of groupsData?.items ?? []) groupNames[g.id] = g.name
  const actorName = (id?: string) => (id ? groupNames[id] || agentName(id) : '')

  const patch = useMutation({
    mutationFn: ({ id, status }: { id: string; status: string }) => api.patchTask(id, status),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['tasks'] }),
  })

  // A pull request shows under the task it is for, when both are listed.
  const listed = new Set(items.map((task) => task.id))
  const parentOf = (task: Task) =>
    task.workType === 'pull_request' && task.parentId && listed.has(task.parentId) ? task.parentId : ''
  const pulls: Record<string, Task[]> = {}
  for (const task of items) {
    const parent = parentOf(task)
    if (parent) (pulls[parent] ??= []).push(task)
  }
  const rows = items
    .filter((task) => !parentOf(task))
    .flatMap((task) => [task, ...(expanded[task.id] ? pulls[task.id] ?? [] : [])])

  return (
    <div className="px-6 py-5">
      <div className="flex flex-col gap-3">
        <div>
          <div className="flex items-center justify-between">
            <h1 className="text-[18px] font-semibold tracking-tight">{t('page.tasks')}</h1>
            <Button size="sm" variant="primary" onClick={() => setCreateOpen(true)}>{t('tasks.newTask')}</Button>
          </div>
          <Dialog open={createOpen} onOpenChange={setCreateOpen}>
            <DialogContent title={t('tasks.newTask')} description={t('tasks.newTaskHint')}>
              <form
                className="flex flex-col gap-3"
                onSubmit={(e) => {
                  e.preventDefault()
                  if (newTitle.trim() && !createTask.isPending) createTask.mutate()
                }}
              >
                {allScope && (
                  <label className="text-[12px] text-muted">
                    {t('tasks.newTaskWorkspace')}
                    <Select
                      className="mt-1"
                      value={newWorkspace || workspaceId}
                      onChange={setNewWorkspace}
                    >
                      {workspaces.map((w) => (
                        <option key={w.id} value={w.id}>
                          {w.name}
                        </option>
                      ))}
                    </Select>
                  </label>
                )}
                <label className="text-[12px] text-muted">
                  {t('tasks.newTaskTitle')}
                  <Input className="mt-1" autoFocus value={newTitle} onChange={(e) => setNewTitle(e.target.value)} />
                </label>
                <label className="text-[12px] text-muted">
                  {t('common.description')}
                  <Textarea
                    className="mt-1"
                    rows={5}
                    value={newBody}
                    onChange={(e) => setNewBody(e.target.value)}
                  />
                </label>
                <label className="text-[12px] text-muted">
                  {t('common.labels')}
                  <Input
                    className="mt-1"
                    value={newLabels}
                    onChange={(e) => setNewLabels(e.target.value)}
                    placeholder={t('tasks.newTaskLabels')}
                  />
                </label>
                {createTask.error && <p className="text-[12px] text-err">{String(createTask.error.message)}</p>}
                <div className="flex justify-end gap-2">
                  <Button type="button" variant="ghost" onClick={() => setCreateOpen(false)}>
                    {t('common.cancel')}
                  </Button>
                  <Button type="submit" variant="primary" disabled={!newTitle.trim() || createTask.isPending}>
                    {t('common.create')}
                  </Button>
                </div>
              </form>
            </DialogContent>
          </Dialog>
          <p className="mt-0.5 text-[12px] text-muted">{t('tasks.subtitle')}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Picker
            size="sm"
            name={t('tasks.views')}
            value={activeView}
            onChange={(id) => (id === NEW_VIEW ? setSaveOpen(true) : applyView(id))}
            options={[
              { value: '', label: t('common.all') },
              ...views.map((v) => ({ value: v.id, label: v.name })),
              { value: NEW_VIEW, label: t('tasks.saveView'), icon: <Plus className="h-3.5 w-3.5 text-muted" />, divided: true },
            ]}
          />
          {activeView && (
            <>
              <button
                title={t('tasks.renameView')}
                onClick={() => {
                  const current = views.find((v) => v.id === activeView)
                  setRenameName(current?.name ?? '')
                  setRenameOpen(true)
                }}
                className="text-muted hover:text-fg"
              >
                <Pencil className="h-3.5 w-3.5" />
              </button>
              <button
                title={t('tasks.deleteView')}
                onClick={() => deleteView.mutate()}
                className="text-muted hover:text-err"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            </>
          )}
          <Dialog open={renameOpen} onOpenChange={setRenameOpen}>
            <DialogContent title={t('tasks.renameView')}>
              <form
                className="flex flex-col gap-3"
                onSubmit={(e) => {
                  e.preventDefault()
                  if (renameName) renameView.mutate()
                }}
              >
                <Input value={renameName} onChange={(e) => setRenameName(e.target.value)} />
                <div className="flex justify-end gap-2">
                  <Button type="button" variant="ghost" onClick={() => setRenameOpen(false)}>
                    {t('common.cancel')}
                  </Button>
                  <Button type="submit" variant="primary" disabled={!renameName || renameView.isPending}>
                    {t('common.save')}
                  </Button>
                </div>
              </form>
            </DialogContent>
          </Dialog>
          <Dialog open={saveOpen} onOpenChange={setSaveOpen}>
            <DialogContent title={t('tasks.saveView')} description={t('tasks.saveViewHint')}>
              <form
                className="flex flex-col gap-3"
                onSubmit={(e) => {
                  e.preventDefault()
                  if (viewName) saveView.mutate()
                }}
              >
                <Input
                  value={viewName}
                  onChange={(e) => setViewName(e.target.value)}
                  placeholder={t('tasks.viewName')}
                />
                {saveView.error && (
                  <p className="text-[12px] text-err">{String(saveView.error.message)}</p>
                )}
                <div className="flex justify-end gap-2">
                  <Button type="button" variant="ghost" onClick={() => setSaveOpen(false)}>
                    {t('common.cancel')}
                  </Button>
                  <Button type="submit" variant="primary" disabled={!viewName || saveView.isPending}>
                    {t('common.save')}
                  </Button>
                </div>
              </form>
            </DialogContent>
          </Dialog>
          <Select
            size="sm"
            name={t('tasks.filterSource')}
            value={provider}
            onChange={setProvider}
            icon={sourceIcon}
          >
            <option value="">{t('common.all')}</option>
            {sources.map((source) => (
              <option key={source} value={source}>
                {sourceName(source)}
              </option>
            ))}
          </Select>
          <Select
            size="sm"
            name={t('tasks.filterType')}
            value={type}
            onChange={setType}
            icon={typeIcon}
          >
            <option value="">{t('common.all')}</option>
            <option value="issue">{t('tasks.typeIssue')}</option>
            <option value="pull_request">{t('tasks.typePullRequest')}</option>
          </Select>
          <Select
            size="sm"
            name={t('nav.iterations')}
            value={iteration}
            onChange={setIteration}
          >
            <option value="">{t('common.all')}</option>
            {iterations.map((it) => (
              <option key={it.id} value={it.id}>
                {it.name}
              </option>
            ))}
          </Select>
          <Input
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder={t('tasks.filterLabel')}
            className="h-7 w-[120px] text-[11.5px]"
          />
          <Select size="sm" name={t('tasks.agent')} value={agent} onChange={setAgent} icon={agentIcon}>
            <option value="">{t('common.all')}</option>
            {agent && !agentsData?.items.some((a) => a.id === agent) && <option value={agent}>{agentName(agent)}</option>}
            {(agentsData?.items ?? []).map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </Select>
          <label className="flex items-center gap-1.5 text-[11px] text-muted">
            <Checkbox checked={unassigned} onChange={setUnassigned} />
            {t('tasks.unassigned')}
          </label>
          {view === 'list' && (
            <div className="flex items-center gap-1 rounded-md border border-line bg-panel/60 p-0.5">
              {TABS.map((tab) => (
                <button
                  key={tab.value}
                  onClick={() => setStatus(tab.value)}
                  className={cn(
                    'rounded px-2 py-1 text-[11.5px]',
                    status === tab.value ? 'bg-panel2 text-fg' : 'text-muted hover:text-fg',
                  )}
                >
                  {t(tab.labelKey)}
                </button>
              ))}
            </div>
          )}
          <div className="flex items-center gap-1 rounded-md border border-line bg-panel/60 p-0.5">
            <button
              onClick={() => setView('list')}
              className={cn(
                'rounded px-1.5 py-1',
                view === 'list' ? 'bg-panel2 text-fg' : 'text-muted hover:text-fg',
              )}
              title={t('tasks.tabList')}
            >
              <LayoutList className="h-3.5 w-3.5" />
            </button>
            <button
              onClick={() => setView('board')}
              className={cn(
                'rounded px-1.5 py-1',
                view === 'board' ? 'bg-panel2 text-fg' : 'text-muted hover:text-fg',
              )}
              title={t('tasks.tabBoard')}
            >
              <Columns3 className="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
      </div>

      {error && <p className="mt-4 text-[12px] text-err">{String(error.message)}</p>}
      {isLoading && <p className="mt-6 text-[12px] text-muted">{t('common.loading')}</p>}

      {view === 'board' ? (
        <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-4">
          {COLUMNS.map((column) => {
            const cards = items.filter((task) => task.status === column.status)
            return (
              <div
                key={column.status}
                onDragOver={(e) => e.preventDefault()}
                onDrop={() => {
                  if (dragId) {
                    patch.mutate({ id: dragId, status: column.status })
                    setDragId('')
                  }
                }}
                className="min-h-[360px] rounded-lg border border-line bg-panel/20 p-2"
              >
                <div className="flex items-center justify-between px-1 pb-2">
                  <span className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wider text-muted">
                    <span className={`h-1.5 w-1.5 rounded-full ${taskStatusDot(column.status)}`} />
                    {t(column.labelKey)}
                  </span>
                  <span className="text-[10.5px] text-muted/70">{cards.length}</span>
                </div>
                <div className="space-y-2">
                  {cards.map((task) => (
                    <TaskCard key={task.id} task={task} onDragStart={() => setDragId(task.id)} onOpen={() => setDrawerId(task.id)} actorName={actorName} />
                  ))}
                  {cards.length === 0 && (
                    <p className="px-1 py-6 text-center text-[11px] text-muted/60">
                      {t('tasks.dropHere')}
                    </p>
                  )}
                </div>
              </div>
            )
          })}
        </div>
      ) : (
        <div className="mt-4 overflow-x-auto rounded-lg border border-line">
          {/* Fixed layout so a long title truncates instead of squeezing the other columns. */}
          <table className="w-full min-w-[820px] table-fixed text-left">
            <colgroup>
              <col />
              <col className="w-[104px]" />
              <col className="w-[120px] 2xl:w-[180px]" />
              {/* On a wide screen the latest comment takes a share of the
                  extra width so it reads instead of truncating at once. */}
              <col className="w-[160px] xl:w-[24%]" />
              <col className="w-[140px]" />
              <col className="w-[150px]" />
            </colgroup>
            <thead>
              <tr className="bg-panel/80 text-[11px] uppercase tracking-wider text-muted/80">
                <th className="px-3 py-2 font-medium">{t('tasks.colTask')}</th>
                <th className="px-3 py-2 font-medium">{t('common.status')}</th>
                <th className="px-3 py-2 font-medium">{t('common.labels')}</th>
                <th className="px-3 py-2 font-medium">{t('tasks.colLatestComment')}</th>
                <th className="px-3 py-2 font-medium">{t('tasks.colExecution')}</th>
                <th className="px-3 py-2 font-medium">{t('common.updated')}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((task) => (
                <tr key={task.id} className="border-t border-line text-[12.5px] hover:bg-panel/40">
                  <td className={cn('px-3 py-2', parentOf(task) && 'pl-9')}>
                    <Link
                      to={`/tasks/${task.id}`}
                      className="flex min-w-0 items-center gap-2 text-fg hover:text-accent2"
                      title={task.title}
                      onClick={(e) => { if (opensElsewhere(e)) return; e.preventDefault(); setDrawerId(task.id) }}
                    >
                      <TaskTypeIcon task={task} />
                      <span className="truncate">{task.title || compactId(task.id, 10)}</span>
                    </Link>
                    <div className="mt-0.5 truncate font-mono text-[10.5px] text-muted">
                      <TaskSourceIcon provider={task.provider} local={task.origin === 'local'} className="mr-1 h-3 w-3" />
                      {task.workType === 'pull_request' ? (
                        <PullRequestTag task={task} />
                      ) : (
                        <>
                          {task.workType} · {task.workId}
                        </>
                      )}
                      {pulls[task.id] && (
                        <button
                          className="ml-2 inline-flex items-center gap-0.5 align-middle hover:text-fg"
                          aria-expanded={Boolean(expanded[task.id])}
                          onClick={() => setExpanded((v) => ({ ...v, [task.id]: !v[task.id] }))}
                        >
                          {expanded[task.id] ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
                          {t('tasks.pullRequestCount', { count: pulls[task.id].length })}
                        </button>
                      )}
                      {allScope && (
                        <span className="ml-2 rounded bg-panel2 px-1 text-[10px] text-muted">
                          {workspaces.find((w) => w.id === task.workspaceId)?.name ??
                            compactId(task.workspaceId, 8)}
                        </span>
                      )}
                    </div>
                  </td>
                  <td className="px-3 py-2">
                    <TaskStatusBadge status={task.status} />
                  </td>
                  <td className="px-3 py-2">
                    <div className="flex flex-wrap gap-1">
                      {(task.labels ?? []).slice(0, 3).map((label) => (
                        <span
                          key={label}
                          className="rounded bg-accent/10 px-1.5 py-0.5 text-[10px] text-accent2"
                        >
                          {label}
                        </span>
                      ))}
                    </div>
                  </td>
                  <td className="px-3 py-2 text-[11.5px] text-muted">
                    {task.lastComment ? (
                      <span className="block truncate" title={task.lastComment}>
                        <span className="text-fg/70">{task.lastCommentBy}: </span>
                        {task.lastComment}
                      </span>
                    ) : (
                      <span className="text-muted/50">—</span>
                    )}
                  </td>
                  <td className="truncate px-3 py-2 text-[11.5px] text-muted">
                    {task.activeAgentId ? (
                      <span className="text-ok">{t('tasks.runningBy', { name: actorName(task.activeAgentId) })}</span>
                    ) : task.assigneeAgentId ? (
                      <span>Agent · {actorName(task.assigneeAgentId)}</span>
                    ) : task.assigneeGroupId ? (
                      <span>{t('tasks.groupBy', { name: actorName(task.assigneeGroupId) })}</span>
                    ) : (
                      <span className="text-muted/50">{t('tasks.unassigned')}</span>
                    )}
                  </td>
                  <td className="truncate px-3 py-2 text-[11.5px] text-muted">
                    {new Date(task.updatedAt).toLocaleString()}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {!isLoading && items.length === 0 && (
            <div className="px-3 py-12 text-center">
              <p className="text-[12.5px] text-muted">{t('tasks.empty')}</p>
              <p className="mt-1 text-[11.5px] text-muted/70">{t('tasks.emptyHint')}</p>
              <Link to="/automations?type=event" className="mt-3 inline-block text-[12px] text-accent2 hover:underline">
                {t('tasks.configureAutomations')}
              </Link>
            </div>
          )}
        </div>
      )}
      {hasMore && (
        <div className="mt-3 flex justify-center">
          <Button size="sm" onClick={loadMore} disabled={loadingMore}>
            {loadingMore ? t('common.loading') : t('common.loadMore')}
          </Button>
        </div>
      )}
      <TaskDrawer id={drawerId} onClose={() => setDrawerId('')} />
    </div>
  )
}

function TaskCard({ task, onDragStart, onOpen, actorName }: { task: Task; onDragStart: () => void; onOpen: () => void; actorName: (id?: string) => string }) {
  const { t } = useI18n()
  const executor = task.activeAgentId || task.assigneeAgentId || task.assigneeGroupId
  const executorName = actorName(executor)
  return (
    <Link
      to={`/tasks/${task.id}`}
      draggable
      onDragStart={onDragStart}
      onClick={(e) => { if (opensElsewhere(e)) return; e.preventDefault(); onOpen() }}
      className="block cursor-grab rounded-md border border-line bg-panel/70 p-2.5 hover:border-line2"
    >
      <div className="flex items-start justify-between gap-2">
        <p className="line-clamp-2 text-[12.5px] text-fg">{task.title || compactId(task.id, 10)}</p>
        <span
          title={executorName || t('tasks.unassigned')}
          className={cn(
            'shrink-0 rounded-full border px-1.5 py-0.5 text-[9.5px] font-medium',
            task.activeAgentId
              ? 'border-ok/40 bg-ok/10 text-ok'
              : executor
                ? 'border-accent/40 bg-accent/10 text-accent2'
                : 'border-line2 bg-panel2 text-muted/60',
          )}
        >
          {executorName ? executorName.slice(0, 1) : '—'}
        </span>
      </div>
      <div className="mt-1.5 flex items-center gap-2 text-[10.5px] text-muted">
        <TaskTypeIcon task={task} className="h-3 w-3" />
        <TaskSourceIcon provider={task.provider} local={task.origin === 'local'} className="h-3 w-3" />
        {task.workType === 'pull_request' ? <PullRequestTag task={task} /> : <span className="truncate font-mono">{task.workId}</span>}
        {task.readyToClose && (
          <span className="rounded bg-ok/15 px-1.5 py-0.5 text-[9.5px] text-ok">
            {t('common.ready')}
          </span>
        )}
        <span className="ml-auto">{t('runs.count', { count: task.runCount ?? 0 })}</span>
      </div>
      {(task.labels ?? []).length > 0 && (
        <div className="mt-1.5 flex flex-wrap gap-1">
          {(task.labels ?? []).slice(0, 2).map((label) => (
            <span key={label} className="rounded bg-accent/10 px-1.5 py-0.5 text-[10px] text-accent2">
              {label}
            </span>
          ))}
        </div>
      )}
    </Link>
  )
}

/** A pull request's number and its state on the platform. */
function PullRequestTag({ task }: { task: Task }) {
  const { t } = useI18n()
  const state = task.platformState ?? ''
  return (
    <span className="inline-flex items-center gap-1 align-middle">
      #{task.workId}
      {['draft', 'open', 'merged', 'closed'].includes(state) && <span>· {t(`pullRequest.${state}`)}</span>}
    </span>
  )
}

// opensElsewhere is a click the browser should keep: a new tab or window
// for the full task page.
function opensElsewhere(e: React.MouseEvent) {
  return e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0
}

function TaskDrawer({ id, onClose }: { id: string; onClose: () => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { data } = useQuery({ queryKey: ['drawer-task', id], queryFn: () => api.task(id), enabled: !!id, refetchInterval: 3000 })
  const { data: agentsData } = useQuery({ queryKey: ['agents', data?.task.workspaceId], queryFn: () => api.agents(data!.task.workspaceId), enabled: !!data?.task.workspaceId })
  const { data: groupsData } = useQuery({ queryKey: ['groups', data?.task.workspaceId], queryFn: () => api.groups(data!.task.workspaceId), enabled: !!data?.task.workspaceId })
  const [agent, setAgent] = useState('')
  const [group, setGroup] = useState('')
  const [extra, setExtra] = useState('')
  const task = data?.task
  const runs = data?.runs ?? []
  const tokens = runs.reduce((sum, run) => sum + (run.inputTokens ?? 0) + (run.outputTokens ?? 0), 0)
  const { data: platformComments } = useQuery({
    queryKey: ['drawer-platform-comments', id],
    queryFn: () => api.listPlatformComments(id),
    enabled: !!id,
    refetchInterval: 30000,
  })
  // Choosing who runs the task is the assignment: automations triggered for
  // this task and Start use it, so it is saved as soon as it changes.
  const assign = useMutation({
    mutationFn: (next: { agentId?: string; groupId?: string }) => api.assignTask(id, next),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['drawer-task', id] })
      qc.invalidateQueries({ queryKey: ['tasks'] })
    },
  })
  const start = useMutation({
    mutationFn: async () => {
      if (group) return api.startGroupRun(id, { groupId: group, prompt: extra.trim() || undefined })
      if (agent) await api.assignTask(id, { agentId: agent })
      return api.startTaskRun(id, { agentId: agent, repo: '', role: 'lead', prompt: extra.trim() || undefined })
    },
    onSuccess: () => {
      setExtra('')
      qc.invalidateQueries({ queryKey: ['drawer-task', id] })
    },
  })
  const summon = useMutation({
    mutationFn: () => api.summonTask(id),
    onSuccess: (result) => {
      setAgent(result.agent.id)
      qc.invalidateQueries({ queryKey: ['drawer-task', id] })
    },
  })
  useEffect(() => {
    if (!task) return
    setAgent(task.assigneeAgentId ?? '')
    setGroup(task.assigneeGroupId ?? '')
  }, [task?.id, task?.assigneeAgentId, task?.assigneeGroupId])
  const agentName = useAgentName()
  if (!id) return null
  return (
    <Drawer
      open
      onOpenChange={(open) => !open && onClose()}
      className="w-[760px]"
      title={
        <>
          {task && <TaskTypeIcon task={task} className="h-4 w-4" />}
          <span className="min-w-0">{task?.title ?? t('common.loading')}</span>
          <TaskStatusBadge status={task?.status ?? 'open'} />
        </>
      }
      description={
        <>
          {task && (task.origin === 'local' ? t('tasks.typeLocal') : providerName(task.provider))} - {task?.workType === 'pull_request' ? <PullRequestTag task={task} /> : task?.workId} - {t('tasks.author')} {task?.author || '-'} - {t('tasks.platformAssignee')} {task?.assignee || '-'}
        </>
      }
      actions={
        <Link
          to={`/tasks/${id}`}
          title={t('tasks.openFull')}
          aria-label={t('tasks.openFull')}
          className="flex h-7 w-7 items-center justify-center rounded-md text-muted hover:bg-panel2 hover:text-fg"
        >
          <Maximize2 className="h-4 w-4" />
        </Link>
      }
    >
      <div>
        <PendingDecision taskId={id} />
      </div>
      <div className="mt-3 flex flex-wrap items-center gap-2">
        <ExecutorSelect
          size="sm"
          agents={agentsData?.items ?? []}
          groups={groupsData?.items ?? []}
          value={{ agentId: agent, groupId: group }}
          emptyLabel={t('tasks.unassigned')}
          onChange={(next) => {
            setAgent(next.agentId ?? '')
            setGroup(next.groupId ?? '')
            assign.mutate(next)
          }}
        />
        <Button size="sm" variant="primary" disabled={(task?.activeRuns ?? 0) > 0 || summon.isPending || start.isPending} onClick={() => summon.mutate()}>
          {(task?.activeRuns ?? 0) > 0 ? t('tasks.summonRunning') : t('tasks.summonAgent')}
        </Button>
        <Button size="sm" variant="ghost" disabled={(task?.activeRuns ?? 0) > 0 || (!agent && !group) || start.isPending} onClick={() => start.mutate()}>
          {(task?.activeRuns ?? 0) > 0 || start.isPending ? 'Running...' : t('task.start')}
        </Button>
      </div>
      <label className="mt-2 block text-[11px] text-muted">
        {t('task.promptOptional')}
        <Textarea
          className="mt-1 min-h-[52px]"
          rows={2}
          value={extra}
          onChange={(e) => setExtra(e.target.value)}
          placeholder={t('task.promptPlaceholder')}
        />
      </label>
      {task?.workType === 'pull_request' && (
        <div className="mt-4">
          <PullRequestPanel task={task} />
        </div>
      )}
      <div className="mt-4">
        <Markdown>{task?.body || t('task.noDescription')}</Markdown>
      </div>
      <div className="mt-4 overflow-hidden rounded-lg border border-line">
        <div className="flex items-center justify-between border-b border-line bg-panel/60 px-3 py-2 text-[11px] text-muted">
          <span>{t('task.activity')} · {t('runs.count', { count: runs.length })}</span>
          <span>tokens: {tokens}</span>
        </div>
        <TaskActivity taskId={id} runs={runs} agentName={agentName} />
      </div>
      {!!(platformComments?.items ?? []).length && (
        <div className="mt-3 rounded-lg border border-line p-3">
          <p className="text-[11px] text-muted">{t('tasks.platformComments')}</p>
          {(platformComments?.items ?? []).map((comment) => (
            <div key={comment.id} className="mt-2 text-[11.5px]">
              <p className="text-[10.5px] text-muted/70">{comment.author || comment.provider}</p>
              <Markdown>{comment.body}</Markdown>
            </div>
          ))}
        </div>
      )}
    </Drawer>
  )
}
