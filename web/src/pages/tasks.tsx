import { useI18n, formatDateTime } from '../lib/i18n'
import { useEffect, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronDown, ChevronRight, CircleDot, Columns3, GitPullRequest, LayoutList, Maximize2, Pencil, Plus, Trash2 } from 'lucide-react'
import { TaskSourceIcon } from '../components/provider-icon'
import { PullRequestPanel } from '../components/pull-request-panel'
import { ColumnChooser, useColumns } from '../components/column-chooser'
import { TaskExecutionState } from '../components/task-execution'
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
import { Textarea } from '../components/ui/textarea'
import { Drawer } from '../components/ui/drawer'
import { TaskCommentBox } from '../components/task-comment-box'
import { Assignees } from '../components/assignees'
import { useAgentName } from '../lib/agent-label'
import { AgentRuntimeIcon } from '../components/agent-name'
import { SourceIcon, SourceName, useSourceName } from '../components/source'
import { ITERATIONS } from '../lib/features'

// Joins a source and one of its projects in the source filter's value.
const PROJECT_SEP = '::'

// The choice in the views dropdown that saves a new one; ids never look like it.
const NEW_VIEW = '+'

const ICON = 'h-3.5 w-3.5 shrink-0'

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

// The list's columns after the task itself, in order.
const ALL_COLUMNS = ['status', 'execution', 'assigned', 'labels', 'comment', 'source', 'priority', 'iteration', 'author', 'runs', 'created', 'updated'] as const
type ListColumn = (typeof ALL_COLUMNS)[number]
const LIST_COLUMNS = ALL_COLUMNS.filter((column) => ITERATIONS || column !== 'iteration')

const DEFAULT_COLUMNS: readonly ListColumn[] = ['status', 'execution', 'assigned', 'updated']

const COLUMN_LABEL: Record<ListColumn, string> = {
  status: 'common.status',
  execution: 'tasks.colExecution',
  assigned: 'tasks.colAssigned',
  labels: 'common.labels',
  comment: 'tasks.colLatestComment',
  source: 'tasks.filterSource',
  priority: 'tasks.colPriority',
  iteration: 'tasks.colIteration',
  author: 'tasks.colAuthor',
  runs: 'tasks.colRuns',
  created: 'tasks.colCreated',
  updated: 'common.updated',
}

const COLUMN_WIDTH: Record<ListColumn, number> = {
  status: 104,
  execution: 190,
  assigned: 170,
  labels: 150,
  comment: 240,
  source: 120,
  priority: 96,
  iteration: 130,
  author: 120,
  runs: 80,
  created: 160,
  updated: 160,
}

/** Choices of where agents are with a task. */
const EXECUTION_CHIPS = ['needs_you', 'running'] as const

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
  const [searchParams, setSearchParams] = useSearchParams()
  const scope = searchParams.get('scope') === 'all' ? 'all' : workspaceId
  const allScope = scope === 'all'
  const [status, setStatus] = useState('')
  const [execution, setExecution] = useState('')
  const { chosen: columns, save: setColumns, reset: resetColumns } = useColumns('tandemesh.tasks.columns', LIST_COLUMNS, DEFAULT_COLUMNS)
  const [view, setView] = useState<'list' | 'board'>('list')
  const [dragId, setDragId] = useState('')
  const [label, setLabel] = useState('')
  // Who has the task: '' anyone, 'me', 'none', or 'agent:<id>' / 'group:<id>'.
  const [owner, setOwner] = useState('')
  const { data: me } = useQuery({ queryKey: ['me'], queryFn: () => api.me() })
  const [iteration, setIteration] = useState('')
  const [provider, setProvider] = useState('')
  const [instance, setInstance] = useState('')
  const [type, setType] = useState('')
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})
  const [drawerId, setDrawerId] = useState('')
  const [activeView, setActiveView] = useState('')
  const [saveOpen, setSaveOpen] = useState(false)
  const [viewName, setViewName] = useState('')
  const [renameOpen, setRenameOpen] = useState(false)
  const [renameName, setRenameName] = useState('')
  const [createOpen, setCreateOpen] = useState(false)
  // The search opens the dialog with a link.
  const wantsNew = searchParams.has('new')
  useEffect(() => {
    if (!wantsNew) return
    setCreateOpen(true)
    setSearchParams((params) => {
      params.delete('new')
      return params
    }, { replace: true })
  }, [wantsNew, setSearchParams])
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
        filters: { status, execution, label, owner, iteration, type, provider, instance },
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
    setProvider(view?.filters.provider ?? '')
    setInstance(view?.filters.instance ?? '')
    setStatus(view?.filters.status ?? '')
    setExecution(view?.filters.execution ?? '')
    setLabel(view?.filters.label ?? '')
    setOwner(view?.filters.owner ?? (view?.filters.agent ? `agent:${view.filters.agent}` : ''))
    setIteration(ITERATIONS ? view?.filters.iteration ?? '' : '')
    setType(view?.filters.type ?? '')
  }

  const { data: iterationsData } = useQuery({
    queryKey: ['iterations', workspaceId],
    queryFn: () => api.iterations(workspaceId),
    enabled: ITERATIONS,
  })
  const iterations = iterationsData?.items ?? []
  const iterationName = (id?: string) => iterations.find((it) => it.id === id)?.name ?? ''

  const effectiveStatus = view === 'board' ? '' : status
  const { items, isLoading, error, hasMore, loadingMore, loadMore } = usePagedList(
    ['tasks', 'paged', scope, effectiveStatus, execution, label, owner, me?.name, iteration, provider, instance, type],
    (cursor) =>
      api.tasks({
        workspace: scope,
        status: effectiveStatus || undefined,
        execution: execution || undefined,
        label: label || undefined,
        member: owner === 'me' ? me?.name || 'me' : undefined,
        unassigned: owner === 'none' || undefined,
        assigneeAgent: owner.startsWith('agent:') ? owner.slice(6) : undefined,
        assigneeGroup: owner.startsWith('group:') ? owner.slice(6) : undefined,
        iteration: iteration || undefined,
        provider: provider || undefined,
        instance: instance || undefined,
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
  // A platform with several projects lists them, by the project each task
  // is in, so one project can be picked.
  const { data: sourcesData } = useQuery({
    queryKey: ['task-sources', scope],
    queryFn: () => api.taskSources(scope),
  })
  const projectsOf = (source: string) => (sourcesData?.items ?? []).filter((item) => item.provider === source && item.instance)
  const { data: agentsData } = useQuery({
    queryKey: ['agents', scope],
    queryFn: () => api.agents(scope),
  })
  const sourceName = useSourceName()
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
            value={instance ? `${provider}${PROJECT_SEP}${instance}` : provider}
            onChange={(value) => {
              const [source, project = ''] = value.split(PROJECT_SEP)
              setProvider(source)
              setInstance(project)
            }}
            icon={(value) => value && <SourceIcon source={value.split(PROJECT_SEP)[0]} />}
          >
            <option value="">{t('common.all')}</option>
            {sources.map((source) => {
              const projects = projectsOf(source)
              if (projects.length < 2) {
                return (
                  <option key={source} value={source}>
                    {sourceName(source)}
                  </option>
                )
              }
              return (
                <optgroup key={source} label={sourceName(source)}>
                  <option value={source}>{t('tasks.allProjects', { source: sourceName(source) })}</option>
                  {projects.map((project) => (
                    <option key={project.instance} value={`${source}${PROJECT_SEP}${project.instance}`}>
                      {project.name || project.instance}
                    </option>
                  ))}
                </optgroup>
              )
            })}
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
          {ITERATIONS && (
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
          )}
          <Input
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder={t('tasks.filterLabel')}
            className="h-7 w-[120px] text-[11.5px]"
          />
          <Select size="sm" name={t('tasks.owner')} value={owner} onChange={setOwner}>
            <option value="">{t('common.all')}</option>
            <option value="me">{t('tasks.ownerMe')}</option>
            <option value="none">{t('tasks.unassigned')}</option>
            {(agentsData?.items ?? []).some((a) => !a.role) && (
              <optgroup label="Agent">
                {(agentsData?.items ?? []).filter((a) => !a.role).map((a) => (
                  <option key={a.id} value={`agent:${a.id}`}>{a.name}</option>
                ))}
              </optgroup>
            )}
            {(groupsData?.items ?? []).length > 0 && (
              <optgroup label={t('tasks.group')}>
                {(groupsData?.items ?? []).map((g) => (
                  <option key={g.id} value={`group:${g.id}`}>{g.name}</option>
                ))}
              </optgroup>
            )}
          </Select>
          <div className="flex items-center gap-1 rounded-md border border-line bg-panel/60 p-0.5">
            {EXECUTION_CHIPS.map((state) => (
              <button
                key={state}
                aria-pressed={execution === state}
                onClick={() => setExecution(execution === state ? '' : state)}
                className={cn('rounded px-2 py-1 text-[11.5px]', execution === state ? 'bg-panel2 text-fg' : 'text-muted hover:text-fg')}
              >
                {t(`execution.${state}`)}
              </button>
            ))}
          </div>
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
          {view === 'list' && (
            <ColumnChooser
              columns={LIST_COLUMNS.map((key) => ({ key, label: t(COLUMN_LABEL[key]) }))}
              chosen={columns}
              onChange={setColumns}
              onReset={resetColumns}
            />
          )}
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
          <table className="w-full table-fixed text-left" style={{ minWidth: 340 + columns.reduce((sum, key) => sum + COLUMN_WIDTH[key], 0) }}>
            <colgroup>
              <col />
              {columns.map((key) => (
                <col key={key} style={{ width: COLUMN_WIDTH[key] }} />
              ))}
            </colgroup>
            <thead>
              <tr className="bg-panel/80 text-[11px] uppercase tracking-wider text-muted/80">
                <th className="px-3 py-2 font-medium">{t('tasks.colTask')}</th>
                {columns.map((key) => (
                  <th key={key} className="truncate px-3 py-2 font-medium">{t(COLUMN_LABEL[key])}</th>
                ))}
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
                  {columns.map((key) => (
                    <td key={key} className="truncate px-3 py-2 text-[11.5px] text-muted">
                      <TaskCell column={key} task={task} actorName={actorName} iterationName={iterationName} />
                    </td>
                  ))}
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

function TaskCell({
  column,
  task,
  actorName,
  iterationName,
}: {
  column: ListColumn
  task: Task
  actorName: (id?: string) => string
  iterationName: (id?: string) => string
}) {
  const { t } = useI18n()
  const none = <span className="text-muted/50">—</span>
  switch (column) {
    case 'status':
      return <TaskStatusBadge status={task.status} />
    case 'execution':
      return <TaskExecutionState task={task} />
    case 'assigned':
      return <Assignees task={task} groupName={(id) => actorName(id)} />
    case 'labels':
      if (!task.labels?.length) return none
      return (
        <div className="flex flex-wrap gap-1">
          {task.labels.slice(0, 3).map((label) => (
            <span key={label} className="rounded bg-accent/10 px-1.5 py-0.5 text-[10px] text-accent2">
              {label}
            </span>
          ))}
        </div>
      )
    case 'comment':
      if (!task.lastComment) return none
      return (
        <span title={task.lastComment}>
          <span className="text-fg/70">{task.lastCommentBy}: </span>
          {task.lastComment}
        </span>
      )
    case 'source':
      return <SourceName source={task.origin === 'local' ? 'local' : task.provider} />
    case 'priority':
      return task.fields?.priority?.join(', ') || none
    case 'iteration':
      return iterationName(task.iterationId) || none
    case 'author':
      return task.author || none
    case 'runs':
      return task.runCount || none
    case 'created':
      return formatDateTime(task.createdAt)
    case 'updated':
      return formatDateTime(task.updatedAt)
  }
}

function TaskCard({ task, onDragStart, onOpen, actorName }: { task: Task; onDragStart: () => void; onOpen: () => void; actorName: (id?: string) => string }) {
  const { t } = useI18n()
  const localMember = task.origin === 'local' || task.provider === 'local' ? task.assigneeMemberId : ''
  const localMemberName = localMember ? task.assignee || localMember : ''
  const executor = task.activeAgentId || task.assigneeAgentId || task.assigneeGroupId || localMember
  const executorName = localMember && executor === localMember ? localMemberName : actorName(executor) || localMemberName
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
            'flex shrink-0 items-center gap-1 rounded-full border px-1.5 py-0.5 text-[9.5px] font-medium',
            task.activeAgentId
              ? 'border-ok/40 bg-ok/10 text-ok'
              : executor
                ? 'border-accent/40 bg-accent/10 text-accent2'
                : 'border-line2 bg-panel2 text-muted/60',
          )}
        >
          <AgentRuntimeIcon id={executor} />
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
      <TaskExecutionState task={task} link={false} className="mt-1.5" />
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
      footer={task && <TaskCommentBox task={task} />}
      title={
        <>
          {task && <TaskTypeIcon task={task} className="h-4 w-4" />}
          <span className="min-w-0">{task?.title ?? t('common.loading')}</span>
          <TaskStatusBadge status={task?.status ?? 'open'} />
        </>
      }
      description={
        <>
          {task && <SourceName source={task.origin === 'local' ? 'local' : task.provider} />} - {task?.workType === 'pull_request' ? <PullRequestTag task={task} /> : task?.workId}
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
        </div>
        <TaskActivity
          taskId={id}
          runs={runs}
          agentName={agentName}
          provider={task && task.origin !== 'local' && task.provider !== 'local' ? task.provider : undefined}
        />
      </div>
    </Drawer>
  )
}
