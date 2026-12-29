import { useI18n } from '../lib/i18n'
import { useEffect, useState, type CSSProperties } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronDown, ChevronRight, CircleDot, Columns3, GitPullRequest, LayoutList, Loader2, Maximize2, Pencil, Plus, Trash2 } from 'lucide-react'
import { TaskSourceIcon } from '../components/provider-icon'
import { PullRequestPanel } from '../components/pull-request-panel'
import { ColumnChooser, useColumns } from '../components/column-chooser'
import { TaskExecutionInline, TaskExecutionState } from '../components/task-execution'
import { TaskActivity } from '../components/task-activity'
import { TaskTypeIcon } from '../components/task-type-icon'
import { api, type Task } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { usePagedList } from '../lib/use-paged'
import { cn, compactId, shortWorkId } from '../lib/utils'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { Dialog, DialogContent } from '../components/ui/dialog'
import { TaskStatusBadge, taskStatusDot } from '../components/status'
import { Markdown } from '../components/markdown'
import { PendingDecision } from '../components/task-execution-panel'
import { Picker, Select } from '../components/ui/select'
import { Textarea } from '../components/ui/textarea'
import { Drawer } from '../components/ui/drawer'
import { Segmented } from '../components/ui/segmented'
import { Badge } from '../components/ui/badge'
import { Table, TableBody, TableCell, TableFrame, TableHead, TableHeader, TableRow } from '../components/ui/table'
import { TaskReview } from '../components/task-review'
import { TaskCommentBox } from '../components/task-comment-box'
import { FirstRunGuide } from '../components/first-run-guide'
import { NewTaskDialog } from '../components/new-task-dialog'
import { Ago } from '../components/ago'
import { AssigneePanel, Assignees } from '../components/assignees'
import { useAgentName } from '../lib/agent-label'
import { AgentRuntimeIcon } from '../components/agent-name'
import { SourceIcon, SourceName, useSourceName } from '../components/source'
import { FilterButton, FilterChips, type TaskFilter } from '../components/task-filters'
import { KeyHints } from '../components/ui/kbd'
import { errorMessage } from '../lib/errors'
import { ITERATIONS } from '../lib/features'
import { CURRENT_ROW, useListKeys } from '../lib/list-keys'
import { useMarkDone } from '../lib/mark-done'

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

/** Columns whose values do not say what they are. */
const NEEDS_LABEL = new Set<ListColumn>(['created', 'author', 'runs', 'priority', 'iteration'])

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
const EXECUTION_CHIPS = ['needs_you', 'running', 'to_review'] as const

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
  const { scope, workspaceId, workspaces } = useWorkspace()
  const [searchParams, setSearchParams] = useSearchParams()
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

  const chosenOwner = owner === 'me' ? t('tasks.ownerMe') : owner === 'none' ? t('tasks.unassigned') : actorName(owner.slice(owner.indexOf(':') + 1))
  const project = instance && (projectsOf(provider).find((item) => item.instance === instance)?.name || instance)
  const filters: TaskFilter[] = [
    // The board has a column for each status.
    ...(view === 'list' ? [{
      key: 'status',
      name: t('common.status'),
      chosen: status && t(`status.${status}`),
      clear: () => setStatus(''),
      control: (
        <Select ariaLabel={t('common.status')} value={status} onChange={setStatus}>
          {TABS.map((tab) => <option key={tab.value} value={tab.value}>{t(tab.labelKey)}</option>)}
        </Select>
      ),
    }] : []),
    {
      key: 'owner',
      name: t('tasks.owner'),
      chosen: owner && chosenOwner,
      clear: () => setOwner(''),
      control: (
        <Select ariaLabel={t('tasks.owner')} value={owner} onChange={setOwner}>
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
      ),
    },
    {
      key: 'source',
      name: t('tasks.filterSource'),
      chosen: provider && [sourceName(provider), project].filter(Boolean).join(' · '),
      clear: () => { setProvider(''); setInstance('') },
      control: (
        <Select
          ariaLabel={t('tasks.filterSource')}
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
      ),
    },
    {
      key: 'type',
      name: t('tasks.filterType'),
      chosen: type && t(type === 'pull_request' ? 'tasks.typePullRequest' : 'tasks.typeIssue'),
      clear: () => setType(''),
      control: (
        <Select
          ariaLabel={t('tasks.filterType')}
          value={type}
          onChange={setType}
          icon={typeIcon}
        >
          <option value="">{t('common.all')}</option>
          <option value="issue">{t('tasks.typeIssue')}</option>
          <option value="pull_request">{t('tasks.typePullRequest')}</option>
        </Select>
      ),
    },
    ...(ITERATIONS ? [{
      key: 'iteration',
      name: t('nav.iterations'),
      chosen: iteration && (iterationName(iteration) || iteration),
      clear: () => setIteration(''),
      control: (
        <Select
          ariaLabel={t('nav.iterations')}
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
      ),
    }] : []),
    {
      key: 'label',
      name: t('common.labels'),
      chosen: label,
      clear: () => setLabel(''),
      control: <Input value={label} onChange={(e) => setLabel(e.target.value)} placeholder={t('tasks.filterLabel')} aria-label={t('common.labels')} />,
    },
  ]

  const markDone = useMarkDone()
  const row = useListKeys(view === 'list' ? rows.map((task) => task.id) : [], {
    open: setDrawerId,
    leave: {
      e: (id) => {
        const task = rows.find((one) => one.id === id)
        if (!task || task.status === 'done' || task.status === 'cancelled') return false
        markDone.mutate(task)
      },
    },
  })

  return (
    <div className="px-6 py-5">
      <div className="flex flex-col gap-3">
        <div>
          <div className="flex items-center justify-between">
            <h1 className="text-xl font-semibold tracking-tight">{t('page.tasks')}</h1>
            <Button size="sm" variant="primary" onClick={() => setCreateOpen(true)}>{t('tasks.newTask')}</Button>
          </div>
          <NewTaskDialog open={createOpen} onOpenChange={setCreateOpen} chooseWorkspace={allScope} />
          <p className="mt-0.5 text-sm text-muted">{t('tasks.subtitle')}</p>
        </div>
        <FirstRunGuide onNewTask={() => setCreateOpen(true)} />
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
              <Button
                size="icon"
                variant="ghost"
                title={t('tasks.renameView')}
                aria-label={t('tasks.renameView')}
                onClick={() => {
                  const current = views.find((v) => v.id === activeView)
                  setRenameName(current?.name ?? '')
                  setRenameOpen(true)
                }}
              >
                <Pencil className="h-3.5 w-3.5" />
              </Button>
              <Button
                size="icon"
                variant="ghost"
                title={t('tasks.deleteView')}
                aria-label={t('tasks.deleteView')}
                onClick={() => deleteView.mutate()}
                className="hover:text-err"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </Button>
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
                  <p className="text-sm text-err">{String(saveView.error.message)}</p>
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
          <Segmented
            value={execution}
            onChange={setExecution}
            options={[{ value: '', label: t('common.all') }, ...EXECUTION_CHIPS.map((state) => ({ value: state, label: t(`execution.${state}`) }))]}
          />
          <FilterButton filters={filters} />
          <div className="ml-auto flex items-center gap-2">
            <Segmented
              value={view}
              onChange={setView}
              options={[
                { value: 'list', title: t('tasks.tabList'), label: <LayoutList className="h-3.5 w-3.5" /> },
                { value: 'board', title: t('tasks.tabBoard'), label: <Columns3 className="h-3.5 w-3.5" /> },
              ]}
            />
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
        <FilterChips filters={filters} />
      </div>

      {error && <p className="mt-4 text-sm text-err">{String(error.message)}</p>}
      {isLoading && <p className="mt-6 text-sm text-muted">{t('common.loading')}</p>}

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
                  <span className="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wider text-muted">
                    <span className={`h-1.5 w-1.5 rounded-full ${taskStatusDot(column.status)}`} />
                    {t(column.labelKey)}
                  </span>
                  <span className="text-xs text-dim">{cards.length}</span>
                </div>
                <div className="space-y-2">
                  {cards.map((task) => (
                    <TaskCard key={task.id} task={task} onDragStart={() => setDragId(task.id)} onOpen={() => setDrawerId(task.id)} actorName={actorName} />
                  ))}
                  {cards.length === 0 && (
                    <p className="px-1 py-6 text-center text-xs text-dim">
                      {t('tasks.dropHere')}
                    </p>
                  )}
                </div>
              </div>
            )
          })}
        </div>
      ) : (
        <TableFrame className="mt-4">
          {/* Fixed layout so a long title truncates instead of squeezing the other columns. */}
          {/* In a narrow window each row folds into the title, with its execution, and a line of the rest. */}
          <Table
            className="min-w-(--table-min) narrow:block narrow:min-w-0"
            style={{ '--table-min': `${340 + columns.reduce((sum, key) => sum + COLUMN_WIDTH[key], 0)}px` } as CSSProperties}
          >
            <colgroup className="narrow:hidden">
              <col />
              {columns.map((key) => (
                <col key={key} style={{ width: COLUMN_WIDTH[key] }} />
              ))}
            </colgroup>
            <TableHeader className="narrow:hidden">
              <TableRow>
                <TableHead>{t('tasks.colTask')}</TableHead>
                {columns.map((key) => (
                  <TableHead key={key}>{t(COLUMN_LABEL[key])}</TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody className="narrow:block">
              {rows.map((task) => (
                <TableRow key={task.id} {...row(task.id)} className={cn(CURRENT_ROW, 'narrow:flex narrow:flex-wrap narrow:items-center narrow:gap-x-3 narrow:gap-y-0.5 narrow:px-3 narrow:py-2.5 narrow:first:border-t-0 narrow:after:order-2 narrow:after:basis-full')}>
                  <TableCell className={cn('narrow:contents', parentOf(task) && 'pl-9')}>
                    <Link
                      to={`/tasks/${task.id}`}
                      className={cn('flex min-w-0 items-center gap-2 text-fg hover:text-accent2 narrow:flex-1', parentOf(task) && 'narrow:pl-6')}
                      title={task.title}
                      onClick={(e) => { if (opensElsewhere(e)) return; e.preventDefault(); setDrawerId(task.id) }}
                    >
                      <TaskTypeIcon task={task} />
                      <span className="truncate">{task.title || compactId(task.id, 10)}</span>
                    </Link>
                    <div className="mt-0.5 truncate font-mono text-xs text-muted narrow:order-3 narrow:mt-0">
                      <TaskSourceIcon provider={task.provider} local={task.origin === 'local'} className="mr-1 h-3 w-3" />
                      {task.workType === 'pull_request' ? (
                        <PullRequestTag task={task} />
                      ) : (
                        <span title={task.workId}>{shortWorkId(task.workId)}</span>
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
                        <Badge className="ml-2 px-1 py-0">
                          {workspaces.find((w) => w.id === task.workspaceId)?.name ??
                            compactId(task.workspaceId, 8)}
                        </Badge>
                      )}
                    </div>
                  </TableCell>
                  {columns.map((key) => (
                    <TableCell
                      key={key}
                      className={cn(
                        'truncate text-sm text-muted narrow:max-w-full narrow:p-0 narrow:has-[[data-none]]:hidden',
                        key === 'updated' && 'narrow:ml-auto',
                        key === 'execution' ? 'narrow:order-1 narrow:max-w-[50%]' : 'narrow:order-3',
                      )}
                    >
                      {/* No header names it here: a second time, or a bare name or number. */}
                      {(NEEDS_LABEL.has(key) || (key === 'updated' && columns.includes('created'))) && (
                        <span className="mr-1 hidden text-dim narrow:inline">{t(COLUMN_LABEL[key])}</span>
                      )}
                      <TaskCell column={key} task={task} actorName={actorName} iterationName={iterationName} />
                    </TableCell>
                  ))}
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {!isLoading && items.length === 0 && (
            <div className="px-3 py-12 text-center">
              <p className="text-base text-muted">{t('tasks.empty')}</p>
              <p className="mt-1 text-sm text-dim">{t('tasks.emptyHint')}</p>
              <Link to="/providers" className="mt-3 inline-block text-sm text-accent2 hover:underline">
                {t('tasks.connectSource')}
              </Link>
            </div>
          )}
        </TableFrame>
      )}
      {view === 'list' && rows.length > 0 && (
        <KeyHints keys={[['J K', t('keys.move')], ['↵', t('keys.open')], ['E', t('task.markDone')]]} />
      )}
      {markDone.error && <p role="alert" className="mt-2 text-sm text-err">{errorMessage(markDone.error)}</p>}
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
  const none = <span data-none className="text-dim">—</span>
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
            <Badge key={label} variant="accent">
              {label}
            </Badge>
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
      return <Ago at={task.createdAt} />
    case 'updated':
      return <Ago at={task.updatedAt} />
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
        <p className="line-clamp-2 text-base text-fg">{task.title || compactId(task.id, 10)}</p>
        <span
          title={executorName || t('tasks.unassigned')}
          className={cn(
            'flex shrink-0 items-center gap-1 rounded-full border px-1.5 py-0.5 text-xs font-medium',
            task.activeAgentId
              ? 'border-ok/40 bg-ok/10 text-ok'
              : executor
                ? 'border-accent2/40 bg-accent2/10 text-accent2'
                : 'border-line2 bg-panel2 text-dim',
          )}
        >
          <AgentRuntimeIcon id={executor} />
          {executorName ? executorName.slice(0, 1) : '—'}
        </span>
      </div>
      <div className="mt-1.5 flex items-center gap-2 text-xs text-muted">
        <TaskTypeIcon task={task} className="h-3 w-3" />
        <TaskSourceIcon provider={task.provider} local={task.origin === 'local'} className="h-3 w-3" />
        {task.workType === 'pull_request' ? <PullRequestTag task={task} /> : <span className="truncate font-mono" title={task.workId}>{shortWorkId(task.workId)}</span>}
        {task.readyToClose && (
          <Badge variant="ok">
            {t('common.ready')}
          </Badge>
        )}
        <span className="ml-auto">{t('runs.count', { count: task.runCount ?? 0 })}</span>
      </div>
      <TaskExecutionState task={task} link={false} className="mt-1.5" />
      {(task.labels ?? []).length > 0 && (
        <div className="mt-1.5 flex flex-wrap gap-1">
          {(task.labels ?? []).slice(0, 2).map((label) => (
            <Badge key={label} variant="accent">
              {label}
            </Badge>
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
          {task?.execution && <TaskExecutionInline task={task} />}
        </>
      }
      description={
        <>
          {task && <SourceName source={task.origin === 'local' ? 'local' : task.provider} />}
          {task?.workType === 'pull_request' ? <> - <PullRequestTag task={task} /></> : task && shortWorkId(task.workId) && <> - <span title={task.workId}>{shortWorkId(task.workId)}</span></>}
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
        {task && <TaskReview task={task} runs={runs} />}
      </div>
      <div className="mt-3 flex flex-wrap items-center gap-2">
        {task && <AssigneePanel inline task={task} agents={agentsData?.items ?? []} groups={groupsData?.items ?? []} />}
        <Button size="sm" variant="primary" disabled={(task?.activeRuns ?? 0) > 0 || summon.isPending || start.isPending} onClick={() => summon.mutate()}>
          {(task?.activeRuns ?? 0) > 0 || summon.isPending || start.isPending ? (
            <>
              <Loader2 className="h-3.5 w-3.5 animate-spin" /> {t('tasks.summonRunning')}
            </>
          ) : (
            t('tasks.summonAgent')
          )}
        </Button>
        {(task?.activeRuns ?? 0) === 0 && !start.isPending && (
          <Button size="sm" disabled={(!agent && !group) || summon.isPending} onClick={() => start.mutate()}>
            {t('task.start')}
          </Button>
        )}
      </div>
      <label className="mt-2 block text-xs text-muted">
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
        <Markdown source={task && task.origin !== 'local' && task.provider !== 'local' ? { provider: task.provider, url: task.url } : undefined}>{task?.body || t('task.noDescription')}</Markdown>
      </div>
      <div className="mt-4 overflow-hidden rounded-lg border border-line">
        <div className="flex items-center justify-between border-b border-line bg-panel/60 px-3 py-2 text-xs text-muted">
          <span>{t('task.activity')} · {t('runs.count', { count: runs.length })}</span>
        </div>
        <TaskActivity
          taskId={id}
          runs={runs}
          agentName={agentName}
          provider={task && task.origin !== 'local' && task.provider !== 'local' ? task.provider : undefined}
          sourceUrl={task?.url}
        />
      </div>
    </Drawer>
  )
}
