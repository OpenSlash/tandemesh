import { PullRequestPanel } from '../components/pull-request-panel'
import { TaskActivity, type ActivityOrder } from '../components/task-activity'
import { TaskReview } from '../components/task-review'
import { TaskCommentBox } from '../components/task-comment-box'
import { TaskTypeIcon } from '../components/task-type-icon'
import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowDownUp, ArrowLeft, ChevronRight, ExternalLink, Play, Trash2, Users, X } from 'lucide-react'
import { allPages, api, hasFeature } from '../lib/api'
import { ExecutorSelect } from '../components/executor-select'
import { AssigneePanel } from '../components/assignees'
import { GroupRunCard } from '../components/group-run-card'
import { rememberTask } from '../lib/recent'
import { useI18n, formatDateTime } from '../lib/i18n'
import { cn, compactId, readableWorkId, shortWorkId } from '../lib/utils'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { Dialog, DialogContent, DialogTrigger } from '../components/ui/dialog'
import { PendingDecision } from '../components/task-execution-panel'
import { Ago } from '../components/ago'
import { Properties, Property, PropertyGroup } from '../components/properties'
import { errorMessage } from '../lib/errors'
import { TaskExecutionInline } from '../components/task-execution'
import { Markdown } from '../components/markdown'
import { TaskSessionsPanel } from '../components/task-sessions-panel'
import { Select } from '../components/ui/select'
import { confirmAction } from '../components/ui/ask'
import { Textarea } from '../components/ui/textarea'
import { Badge } from '../components/ui/badge'
import { Segmented } from '../components/ui/segmented'
import { useAgentName } from '../lib/agent-label'
import { AgentSelect } from '../components/agent-name'
import { SourceName, useSourceName } from '../components/source'
import { useWorkspace } from '../lib/workspace'
import { ITERATIONS } from '../lib/features'

/** Each task starts afresh: a note or a choice made for one is not for the next. */
export default function TaskDetailPage() {
  return <TaskDetail key={useParams().id} />
}

function TaskDetail() {
  const { t } = useI18n()
  const { id = '' } = useParams()
  const { workspaces } = useWorkspace()
  const qc = useQueryClient()
  const [agentId, setAgentId] = useState('claude')
  const [assignGroup, setAssignGroup] = useState('')
  const [repo, setRepo] = useState('')
  const [prompt, setPrompt] = useState('')
  const [role, setRole] = useState('implementer')
  const [noteBody, setNoteBody] = useState('')
  const [open, setOpen] = useState(false)
  const [teamOpen, setTeamOpen] = useState(false)
  const [activityTab, setActivityTab] = useState<'activity' | 'sessions'>('activity')
  const [activityOrder, setActivityOrder] = useState<ActivityOrder>(() =>
    window.localStorage.getItem('tandemesh.task.activityOrder') === 'desc' ? 'desc' : 'asc',
  )
  const [teamRepo, setTeamRepo] = useState('')
  const [teamAgents, setTeamAgents] = useState({ lead: 'claude', implementer: 'codex', reviewer: 'claude' })

  const { data, isLoading, error } = useQuery({
    queryKey: ['task', id],
    queryFn: () => api.task(id),
    refetchInterval: 3000,
  })
  const task = data?.task
  const runs = data?.runs ?? []
  const { data: agentsData } = useQuery({
    queryKey: ['agents', task?.workspaceId],
    queryFn: () => api.agents(task!.workspaceId),
    enabled: !!task?.workspaceId,
  })
  const agents = agentsData?.items ?? []
  const agentName = useAgentName()
  const { data: me } = useQuery({
    queryKey: ['me'],
    queryFn: () => api.me(),
  })
  const [fieldDrafts, setFieldDrafts] = useState<Record<string, string>>({})
  const [customDrafts, setCustomDrafts] = useState<Record<string, string>>({})
  const splitValues = (value: string) => value.split(',').map((entry) => entry.trim()).filter(Boolean)
  const saveCustomFields = useMutation({
    mutationFn: () =>
      api.updateTaskFields(id, {
        fields: Object.fromEntries(
          Object.entries(customDrafts).map(([name, value]) => [name, value.trim() ? [value.trim()] : []]),
        ),
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['task', id] }),
  })
  const updateTaskFields = useMutation({
    mutationFn: () =>
      api.updateTaskFields(id, {
        fields: Object.fromEntries(
          fieldSchema.filter(fieldChanged).map((field) => [field.key, fieldValues(field)]),
        ),
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['task', id] }),
  })
  useEffect(() => {
    if (task?.assigneeGroupId) {
      setAssignGroup(task.assigneeGroupId)
      setAgentId('')
    } else if (task?.assigneeAgentId) {
      setAgentId(task.assigneeAgentId)
      setAssignGroup('')
    }
  }, [task?.assigneeAgentId, task?.assigneeGroupId])
  useEffect(() => {
    if (task?.id) rememberTask({ id: task.id, title: task.title, workspaceId: task.workspaceId })
  }, [task?.id, task?.title, task?.workspaceId])

  const { data: iterationsData } = useQuery({
    queryKey: ['iterations', task?.workspaceId],
    queryFn: () => api.iterations(task!.workspaceId),
    enabled: ITERATIONS && !!task?.workspaceId,
  })
  const iterations = iterationsData?.items ?? []
  const { data: groupsData } = useQuery({
    queryKey: ['groups', task?.workspaceId],
    queryFn: () => api.groups(task!.workspaceId),
    enabled: !!task?.workspaceId,
  })
  const groups = groupsData?.items ?? []
  const { data: workspaceTasks } = useQuery({
    queryKey: ['tasks', task?.workspaceId, 'every'],
    queryFn: () => allPages((cursor) => api.tasks({ workspace: task!.workspaceId, cursor })).then((items) => ({ items })),
    enabled: !!task?.workspaceId,
  })
  const { data: children } = useQuery({
    queryKey: ['task-children', id],
    queryFn: () => api.taskChildren(id),
    enabled: !!task,
  })
  const { data: dependencies } = useQuery({
    queryKey: ['task-dependencies', id],
    queryFn: () => api.taskDependencies(id),
    enabled: !!task,
  })
  const setIteration = useMutation({
    mutationFn: (iterationId: string) => api.setTaskIteration(id, iterationId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['task', id] }),
  })

  useEffect(() => {
    api.markTaskRead(id).catch(() => {})
  }, [id])
  const { data: activity } = useQuery({
    queryKey: ['task-activity', id],
    queryFn: () => api.taskActivity(id, 500, undefined, 'milestones'),
    refetchInterval: 4000,
  })
  const pipelineFollowups = (activity?.items ?? []).filter((item) => item.type === 'task.pipeline_followup')
  const pipeline = (activity?.items ?? []).find((item) => item.type === 'task.pipeline')?.payload as
    | { status?: string; ref?: string; sha?: string; url?: string }
    | undefined
  const { data: taskSessionsData } = useQuery({
    queryKey: ['task-sessions', id],
    queryFn: () => api.sessions(task!.workspaceId, id),
    enabled: !!task?.workspaceId,
    refetchInterval: 5000,
  })
  const taskSessions = taskSessionsData?.sessions ?? []
  useEffect(() => {
    setActivityTab('activity')
  }, [id])
  useEffect(() => {
    if (activityTab === 'sessions' && taskSessions.length === 0) setActivityTab('activity')
  }, [activityTab, taskSessions.length])
  const { data: notes } = useQuery({
    queryKey: ['task-notes', id],
    queryFn: () => api.taskNotes(id),
  })
  const { data: pullRequests } = useQuery({
    queryKey: ['task-pull-requests', id],
    queryFn: () => api.taskPullRequests(id),
  })
  const syncPullRequests = useMutation({
    mutationFn: () => api.syncTaskPullRequests(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['task-pull-requests', id] }),
  })
  const { data: taskCommits } = useQuery({
    queryKey: ['task-commits', id],
    queryFn: () => api.taskCommits(id),
  })
  const syncTaskCommits = useMutation({
    mutationFn: () => api.syncTaskCommits(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['task-commits', id] }),
  })
  const { data: providerList } = useQuery({ queryKey: ['providers'], queryFn: api.providers })
  const can = (feature: Parameters<typeof hasFeature>[2]) => hasFeature(providerList?.items, task?.provider, feature)
  const fieldSchema = providerList?.items.find((provider) => provider.id === task?.provider)?.fieldSchema ?? []
  const fieldValues = (field: { key: string; multi?: boolean }) => {
    const raw = fieldDrafts[field.key] ?? ''
    return field.multi ? splitValues(raw) : raw.trim() ? [raw.trim()] : []
  }
  const fieldChanged = (field: { key: string; multi?: boolean }) => {
    const values = fieldValues(field)
    const original = task?.fields?.[field.key] ?? []
    return values.length !== original.length || values.some((value, index) => value !== original[index])
  }
  const hasFieldChanges = fieldSchema.some(fieldChanged)
  useEffect(() => {
    if (!task) return
    const schema = providerList?.items.find((provider) => provider.id === task.provider)?.fieldSchema ?? []
    const known = new Set(schema.map((field) => field.key))
    const next: Record<string, string> = {}
    for (const field of schema) {
      const live = (task.fields?.[field.key] ?? []).join(', ')
      const prefix = field.labelPrefix?.toLowerCase()
      const legacy = prefix
        ? task.labels?.find((label) => label.toLowerCase().startsWith(prefix))?.slice(prefix.length) ?? ''
        : ''
      next[field.key] = live || legacy
    }
    setFieldDrafts(next)
    setCustomDrafts(Object.fromEntries(
      Object.entries(task.fields ?? {})
        .filter(([key]) => !known.has(key))
        .map(([key, values]) => [key, values.join(', ')]),
    ))
  }, [task?.id, task?.labels, task?.fields, providerList])
  const { data: fieldOptions } = useQuery({
    queryKey: ['task-field-options', id],
    queryFn: () => api.taskFieldOptions(id),
    enabled: can('fields.catalog'),
  })
  const { data: fieldMetadata } = useQuery({
    queryKey: ['task-field-metadata', id],
    queryFn: () => api.taskFieldMetadata(id),
    enabled: can('fields.metadata'),
  })
  // Pull requests and commits come from the task's code host; other
  // trackers have none, so the panels only show where they can fill.
  const hasCodeHost = can('pullRequests') || can('commits') || (pullRequests?.items.length ?? 0) > 0 || (taskCommits?.items.length ?? 0) > 0
  const { data: taskAttachments } = useQuery({
    queryKey: ['task-attachments', id],
    queryFn: () => api.taskAttachments(id),
  })
  const setStatus = useMutation({
    mutationFn: (status: string) => api.patchTask(id, status),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['task', id] }),
  })
  const navigate = useNavigate()
  const removeTask = useMutation({
    mutationFn: () => api.deleteTask(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['tasks'] })
      navigate('/tasks')
    },
  })
  const addNote = useMutation({
    mutationFn: () => api.addTaskNote(id, noteBody),
    onSuccess: () => {
      setNoteBody('')
      qc.invalidateQueries({ queryKey: ['task-notes', id] })
    },
  })
  const invalidateRelations = () => {
    qc.invalidateQueries({ queryKey: ['task', id] })
    qc.invalidateQueries({ queryKey: ['task-children', id] })
    qc.invalidateQueries({ queryKey: ['task-dependencies', id] })
  }
  const setParent = useMutation({
    mutationFn: (parentId: string) => api.setTaskParent(id, parentId),
    onSuccess: invalidateRelations,
  })
  const addDependency = useMutation({
    mutationFn: (dependsOn: string) => api.addTaskDependency(id, dependsOn),
    onSuccess: invalidateRelations,
  })
  const removeDependency = useMutation({
    mutationFn: (dependsOn: string) => api.removeTaskDependency(id, dependsOn),
    onSuccess: invalidateRelations,
  })
  const start = useMutation({
    mutationFn: async () => {
      if (assignGroup) return api.startGroupRun(id, { groupId: assignGroup, repo, prompt: prompt || undefined })
      if (agentId) await api.assignTask(id, { agentId })
      return api.startTaskRun(id, { agentId, repo, role, prompt: prompt || undefined })
    },
    onSuccess: () => {
      setOpen(false)
      setPrompt('')
      qc.invalidateQueries({ queryKey: ['task', id] })
      qc.invalidateQueries({ queryKey: ['task-group-runs', id] })
    },
  })
  const assign = useMutation({
    mutationFn: () => api.assignTask(id, assignGroup ? { groupId: assignGroup } : { agentId }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['task', id] }),
  })
  const startTeam = useMutation({
    mutationFn: async () => {
      return api.startTaskTeam(id, {
        repo: teamRepo,
        roles: [
          { role: 'lead', agentId: teamAgents.lead },
          { role: 'implementer', agentId: teamAgents.implementer },
          { role: 'reviewer', agentId: teamAgents.reviewer },
        ],
      })
    },
    onSuccess: () => {
      setTeamOpen(false)
      qc.invalidateQueries({ queryKey: ['task', id] })
    },
  })
  const isLocalTask = task?.origin === 'local' || task?.provider === 'local'
  const sourceLabel = useSourceName()
  const sourceProjectName = task?.instanceName || task?.instance || ''
  const workspaceName = workspaces.find((workspace) => workspace.id === task?.workspaceId)?.name ?? ''
  const composerBox = task ? (
    <TaskCommentBox
      task={task}
      className={cn('bg-panel/40 p-3', activityOrder === 'asc' ? 'border-t border-line' : 'border-b border-line')}
    />
  ) : null

  const otherTasks = (workspaceTasks?.items ?? []).filter((item) => item.id !== id)
  const editsFields = can('fields.catalog') && can('fields.update')
  const editsCustom = can('fields.metadata') && can('fields.update')
  // In the properties, or under the title where those are below the page.
  const statusSelect = task && (
    <Select
      size="sm"
      ariaLabel={t('common.status')}
      value={task.status}
      onChange={(chosen) => setStatus.mutate(chosen)}
    >
      <option value="open">{t('status.open')}</option>
      <option value="in_progress">{t('status.in_progress')}</option>
      <option value="done">{t('status.done')}</option>
      <option value="cancelled">{t('status.cancelled')}</option>
    </Select>
  )

  return (
    <div className="mx-auto max-w-[1180px] px-6 py-5 2xl:max-w-[1760px]">
      <Link to="/tasks" className="inline-flex items-center gap-1 text-sm text-muted hover:text-fg">
        <ArrowLeft className="h-3.5 w-3.5" /> {t('page.tasks')}
      </Link>

      {error && <p className="mt-4 text-sm text-err">{String(error.message)}</p>}
      {isLoading && <p className="mt-6 text-sm text-muted">{t('common.loading')}</p>}

      {task && (
        <>
          <div className="mt-3 flex items-start justify-between gap-4">
            <div className="min-w-0">
              <h1 className="truncate text-xl font-semibold tracking-tight">{task.title}</h1>
              <div className="mt-1 flex items-center gap-2 text-sm text-muted">
                {task.workType === 'pull_request' && <TaskTypeIcon task={task} />}
                <SourceName source={task.provider} />
                {shortWorkId(task.workId) && (
                  <>
                    <span>·</span>
                    <span className="font-mono" title={task.workId}>{shortWorkId(task.workId)}</span>
                  </>
                )}
                {task.execution && <TaskExecutionInline task={task} />}
                <span className="xl:hidden">{statusSelect}</span>
                {task.url && (
                  <a
                    href={task.url}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-1 text-accent2 hover:underline"
                  >
                    {t('task.openOn', { source: sourceLabel(task.provider) })} <ExternalLink className="h-3 w-3" />
                  </a>
                )}
              </div>
            </div>
            <div className="flex items-center gap-2">
              {task.readyToClose && task.status !== 'done' && task.execution?.state !== 'to_review' && (
                <Button size="sm" onClick={() => setStatus.mutate('done')}>
                  {t('task.markDone')}
                </Button>
              )}
              {task.provider === 'local' && (
                <Button
                  variant="ghost"
                  size="sm"
                  className="text-err"
                  title={removeTask.error instanceof Error ? removeTask.error.message : t('task.deleteHint')}
                  disabled={removeTask.isPending}
                  onClick={async () => {
                    if (await confirmAction({ action: t('common.delete'), message: t('task.deleteConfirm', { title: task.title }), danger: true })) removeTask.mutate()
                  }}
                >
                  <Trash2 className="h-3.5 w-3.5" /> {t('common.delete')}
                </Button>
              )}
              <Dialog open={teamOpen} onOpenChange={setTeamOpen}>
                <DialogTrigger asChild>
                  <Button variant="ghost" size="sm">
                    <Users className="h-3.5 w-3.5" /> {t('task.startTeam')}
                  </Button>
                </DialogTrigger>
                <DialogContent title={t('task.startTeam')} description={t('task.startTeamHint')}>
                  <form
                    className="flex flex-col gap-3"
                    onSubmit={(e) => {
                      e.preventDefault()
                      startTeam.mutate()
                    }}
                  >
                    <label className="text-sm text-muted">
                      {t('common.repository')}
                      <Input
                        className="mt-1"
                        value={teamRepo}
                        onChange={(e) => setTeamRepo(e.target.value)}
                        placeholder="acme/api"
                      />
                    </label>
                    {(['lead', 'implementer', 'reviewer'] as const).map((r) => (
                        <label key={r} className="text-sm text-muted">
                          {t(`roles.${r}`)}
                          <AgentSelect
                            className="mt-1"
                            ids={['claude', 'codex', ...agents.map((a) => a.id)]}
                            value={teamAgents[r]}
                            onChange={(id) => setTeamAgents({ ...teamAgents, [r]: id })}
                          />
                        </label>
                      ))}
                    {startTeam.error && (
                      <p className="text-sm text-err">{String(startTeam.error.message)}</p>
                    )}
                    <div className="flex justify-end gap-2">
                      <Button type="button" variant="ghost" onClick={() => setTeamOpen(false)}>
                        {t('common.cancel')}
                      </Button>
                      <Button type="submit" variant="primary" disabled={startTeam.isPending}>
                        {t('task.startTeam')}
                      </Button>
                    </div>
                  </form>
                </DialogContent>
              </Dialog>
              <Dialog open={open} onOpenChange={setOpen}>
              <DialogTrigger asChild>
                <Button variant="primary" size="sm">
                  <Play className="h-3.5 w-3.5" /> {t('task.startAgent')}
                </Button>
              </DialogTrigger>
              <DialogContent title={t('task.startAgent')} description={t('task.startAgentHint')}>
                <form
                  className="flex flex-col gap-3"
                  onSubmit={(e) => {
                    e.preventDefault()
                    start.mutate()
                  }}
                >
                  <label className="text-sm text-muted">
                    {t('tasks.executor')}
                    <ExecutorSelect
                      className="mt-1"
                      agents={agents}
                      groups={groups}
                      value={{ agentId, groupId: assignGroup }}
                      onChange={(next) => {
                        setAgentId(next.agentId ?? '')
                        setAssignGroup(next.groupId ?? '')
                      }}
                    />
                  </label>
                  {!assignGroup && (
                  <label className="text-sm text-muted">
                    {t('common.role')}
                    <Select
                      className="mt-1"
                      value={role}
                      onChange={setRole}
                    >
                      <option value="lead">{t('roles.lead')}</option>
                      <option value="implementer">{t('roles.implementer')}</option>
                      <option value="reviewer">{t('roles.reviewer')}</option>
                    </Select>
                  </label>
                  )}
                  <label className="text-sm text-muted">
                    {t('common.repository')}
                    <Input
                      className="mt-1"
                      value={repo}
                      onChange={(e) => setRepo(e.target.value)}
                      placeholder={t('task.repoPlaceholder')}
                    />
                  </label>
                  <label className="text-sm text-muted">
                    {t('task.promptOptional')}
                    <Textarea
                      className="mt-1 min-h-[72px]"
                      rows={3}
                      value={prompt}
                      onChange={(e) => setPrompt(e.target.value)}
                      placeholder={t('task.promptPlaceholder')}
                    />
                  </label>
                  {start.error && <p className="text-sm text-err">{String(start.error.message)}</p>}
                  <div className="flex justify-end gap-2">
                    <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
                      {t('common.cancel')}
                    </Button>
                    <Button
                      type="button"
                      disabled={(!agentId && !assignGroup) || assign.isPending}
                      onClick={() => assign.mutate()}
                    >
                      {t('task.assign')}
                    </Button>
                    <Button type="submit" variant="primary" disabled={(!agentId && !assignGroup) || start.isPending}>
                      {t('task.start')}
                    </Button>
                  </div>
                </form>
              </DialogContent>
              </Dialog>
            </div>
          </div>

          <PendingDecision taskId={id} />
          <TaskReview task={task} runs={runs} />

          <div className="mt-5 grid grid-cols-1 items-start gap-5 xl:grid-cols-[minmax(0,1fr)_300px] 2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_300px]">
            <div className="min-w-0 space-y-5 2xl:contents">
              <section className="min-w-0 space-y-4">
                <h2 className="text-sm font-semibold text-fg/80">{t('task.zoneTask')}</h2>
                {task.workType === 'pull_request' && <PullRequestPanel task={task} />}
                <div className="rounded-lg border border-line bg-panel/40 p-4">
                  <h2 className="text-xs font-medium uppercase tracking-wider text-muted">
                    {t('common.description')}
                  </h2>
                  {task.body ? (
                    <Markdown className="mt-2" source={isLocalTask ? undefined : { provider: task.provider, url: task.url }}>{task.body}</Markdown>
                  ) : (
                    <p className="mt-2 text-base text-muted">{t('task.noDescription')}</p>
                  )}
                </div>

                <div className="overflow-hidden rounded-lg border border-line">
                  <header className="flex items-center justify-between border-b border-line bg-panel/60 px-3 py-2">
                    {taskSessions.length > 0 ? (
                      <Segmented
                        size="sm"
                        value={activityTab}
                        onChange={setActivityTab}
                        options={[
                          { value: 'activity', label: t('task.activity') },
                          {
                            value: 'sessions',
                            title: t('task.foldSessionsHint'),
                            label: <>{t('task.foldSessions')} <span className="text-xs text-muted">{taskSessions.length}</span></>,
                          },
                        ]}
                      />
                    ) : (
                      <span className="text-sm font-medium">{t('task.activity')}</span>
                    )}
                    <div className="flex items-center gap-2">
                      <span className="text-xs text-muted">{t('runs.count', { count: runs.length })}</span>
                      {activityTab === 'activity' && (
                        <Button
                          size="xs"
                          variant="ghost"
                          className="-my-1"
                          title={t('task.activityOrderHint')}
                          onClick={() => {
                            const next = activityOrder === 'asc' ? 'desc' : 'asc'
                            setActivityOrder(next)
                            window.localStorage.setItem('tandemesh.task.activityOrder', next)
                          }}
                        >
                          <ArrowDownUp className="h-3 w-3" />
                          {activityOrder === 'asc' ? t('task.oldestFirst') : t('task.newestFirst')}
                        </Button>
                      )}
                    </div>
                  </header>
                  {activityTab === 'sessions' && taskSessions.length > 0 ? (
                    <TaskSessionsPanel sessions={taskSessions} />
                  ) : (
                    <>
                      {activityOrder === 'desc' && composerBox}
                      <TaskActivity
                        taskId={id}
                        runs={runs}
                        agentName={agentName}
                        groupName={(gid) => groups.find((g) => g.id === gid)?.name ?? compactId(gid ?? '', 8)}
                        provider={isLocalTask ? undefined : task.provider}
                        sourceUrl={task.url}
                        order={activityOrder}
                      />
                      {activityOrder === 'asc' && composerBox}
                    </>
                  )}
                </div>

              </section>

              <section className="min-w-0 space-y-4">
                <h2 className="text-sm font-semibold text-fg/80">{t('task.zoneWork')}</h2>
                <GroupRunCard taskId={id} groups={groups} />

                {hasCodeHost && (
                  <>
                    <div className="rounded-lg border border-line bg-panel/40 p-4">
                      <div className="flex items-center justify-between gap-2">
                        <h2 className="text-xs font-medium uppercase tracking-wider text-muted">
                          {t('task.pullRequests')} <span className="text-dim">{pullRequests?.items.length ?? 0}</span>
                        </h2>
                        <Button
                          size="sm"
                          variant="ghost"
                          disabled={syncPullRequests.isPending || !can('pullRequests')}
                          onClick={() => syncPullRequests.mutate()}
                        >
                          {t('task.refreshPullRequests')}
                        </Button>
                      </div>
                      <div className="mt-2 space-y-2">
                        {(pullRequests?.items ?? []).map((pr) => (
                          <a
                            key={pr.id}
                            href={pr.url}
                            target="_blank"
                            rel="noreferrer"
                            className="flex items-center gap-2 rounded border border-line2/60 px-2 py-1.5 hover:text-fg"
                          >
                            <span className="font-mono text-xs text-muted">#{pr.number}</span>
                            <span className="min-w-0 flex-1 truncate text-sm">{pr.title}</span>
                            <Badge>{pr.state}</Badge>
                            <ExternalLink className="h-3 w-3 text-muted" />
                          </a>
                        ))}
                        {(pullRequests?.items ?? []).length === 0 && (
                          <p className="text-sm text-muted">{t('task.noPullRequests')}</p>
                        )}
                      </div>
                    </div>

                    <div className="rounded-lg border border-line bg-panel/40 p-4">
                      <div className="flex items-center justify-between gap-2">
                        <h2 className="text-xs font-medium uppercase tracking-wider text-muted">
                          {t('task.commits')} <span className="text-dim">{taskCommits?.items.length ?? 0}</span>
                        </h2>
                        <Button
                          size="sm"
                          variant="ghost"
                          disabled={syncTaskCommits.isPending || !can('commits')}
                          onClick={() => syncTaskCommits.mutate()}
                        >
                          {t('task.refreshCommits')}
                        </Button>
                      </div>
                      <div className="mt-2 space-y-2">
                        {(taskCommits?.items ?? []).map((commit) => (
                          <a
                            key={commit.id}
                            href={commit.url}
                            target="_blank"
                            rel="noreferrer"
                            className="flex items-center gap-2 rounded border border-line2/60 px-2 py-1.5 hover:text-fg"
                          >
                            <span className="font-mono text-xs text-muted">{commit.sha.slice(0, 8)}</span>
                            <span className="min-w-0 flex-1 truncate text-sm">{commit.message.split('\n')[0]}</span>
                            <ExternalLink className="h-3 w-3 text-muted" />
                          </a>
                        ))}
                        {(taskCommits?.items ?? []).length === 0 && (
                          <p className="text-sm text-muted">{t('task.noCommits')}</p>
                        )}
                      </div>
                    </div>
                  </>
                )}


              </section>
            </div>

            <Properties>
              <PropertyGroup>
                <Property label={t('common.status')} className="hidden xl:flex">{statusSelect}</Property>
                <Property label={t('meta.assignee')}>
                  <AssigneePanel className="w-full pt-1" task={task} agents={agents} groups={groups} />
                </Property>
                {task.labels.length > 0 && (
                  <Property label={t('common.labels')}>
                    {task.labels.map((label) => <Badge key={label} variant="accent">{label}</Badge>)}
                  </Property>
                )}
                {editsFields && fieldSchema.map((field) => {
                  const label = t(field.labelKey)
                  const options = fieldOptions?.options[field.key] ?? []
                  const value = fieldDrafts[field.key] ?? ''
                  const values = splitValues(value)
                  const onChange = (next: string) => setFieldDrafts((prev) => ({ ...prev, [field.key]: next }))
                  return (
                    <Property key={field.key} label={label}>
                      {options.length === 0 ? (
                        <Input className="h-7" aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />
                      ) : field.multi ? (
                        <>
                          {values.map((entry) => (
                            <Badge key={entry} className="text-fg">
                              {entry}
                              <button type="button" aria-label={`${t('common.remove')} ${entry}`} className="hover:text-err" onClick={() => onChange(values.filter((item) => item !== entry).join(', '))}>×</button>
                            </Badge>
                          ))}
                          <Select
                            size="sm"
                            ariaLabel={label}
                            value=""
                            onChange={(chosen) => {
                              if (!chosen || values.includes(chosen)) return
                              onChange([...values, chosen].join(', '))
                            }}
                          >
                            <option value="">{t('common.add')}</option>
                            {options.map((option) => <option key={option} value={option}>{option}</option>)}
                          </Select>
                        </>
                      ) : (
                        <Select size="sm" ariaLabel={label} value={value} onChange={onChange}>
                          <option value="">{t('common.none')}</option>
                          {[...new Set([...(value ? [value] : []), ...options])].map((option) => <option key={option} value={option}>{option}</option>)}
                        </Select>
                      )}
                    </Property>
                  )
                })}
                {editsFields && hasFieldChanges && (
                  <div className="flex justify-end">
                    <Button size="sm" disabled={updateTaskFields.isPending} onClick={() => updateTaskFields.mutate()}>{t('task.updateFields')}</Button>
                  </div>
                )}
                {can('fields.catalog') && Object.entries(task.fields ?? {}).map(([key, values]) => {
                  const field = fieldSchema.find((one) => one.key === key)
                  // Those that can be edited show above.
                  if (values.length === 0 || (field ? editsFields : editsCustom)) return null
                  return <Property key={key} label={field ? t(field.labelKey) : key}>{values.map((value) => <Badge key={value}>{value}</Badge>)}</Property>
                })}
                {editsCustom && Object.keys(customDrafts).length > 0 && (
                  <>
                    {Object.entries(customDrafts).map(([name, value]) => {
                      const meta = fieldMetadata?.fields[name]
                      return (
                        <Property key={name} label={name}>
                          {meta?.allowed && meta.allowed.length > 0 ? (
                            <Select size="sm" ariaLabel={name} value={value} onChange={(chosen) => setCustomDrafts((prev) => ({ ...prev, [name]: chosen }))}>
                              <option value="">—</option>
                              {meta.allowed.map((option) => <option key={option} value={option}>{option}</option>)}
                            </Select>
                          ) : (
                            <Input
                              className="h-7"
                              aria-label={name}
                              type={meta?.type === 'number' ? 'number' : 'text'}
                              value={value}
                              onChange={(e) => setCustomDrafts((prev) => ({ ...prev, [name]: e.target.value }))}
                            />
                          )}
                        </Property>
                      )
                    })}
                    <div className="flex justify-end">
                      <Button size="sm" disabled={saveCustomFields.isPending} onClick={() => saveCustomFields.mutate()}>{t('task.updateCustomFields')}</Button>
                    </div>
                  </>
                )}
                {ITERATIONS && (
                  <Property label={t('meta.iteration')}>
                    <Select size="sm" ariaLabel={t('meta.iteration')} value={task.iterationId ?? ''} onChange={(chosen) => setIteration.mutate(chosen)}>
                      <option value="">{t('common.none')}</option>
                      {iterations.map((it) => <option key={it.id} value={it.id}>{it.name}</option>)}
                    </Select>
                  </Property>
                )}
              </PropertyGroup>

              {pipeline && (
                <PropertyGroup
                  title={t('task.pipeline')}
                  action={pipeline.url && (
                    <a href={pipeline.url} target="_blank" rel="noreferrer" aria-label={t('meta.openLink')} className="text-muted hover:text-fg">
                      <ExternalLink className="h-3.5 w-3.5" />
                    </a>
                  )}
                >
                  <div className="flex flex-wrap items-center gap-2 text-xs text-muted">
                    <Badge className="text-fg">{pipeline.status || '—'}</Badge>
                    {pipeline.ref && <span className="font-mono">{pipeline.ref}</span>}
                    {pipeline.sha && <span className="font-mono">{pipeline.sha.slice(0, 8)}</span>}
                  </div>
                  {pipelineFollowups.length > 0 && (
                    <div className="flex flex-wrap items-center gap-2 text-xs text-muted">
                      <span>{t('task.pipelineRepairs', { count: pipelineFollowups.length })}</span>
                      {pipelineFollowups.slice(0, 3).map((item, index) => {
                        const runId = typeof item.payload?.runId === 'string' ? item.payload.runId : ''
                        return runId ? (
                          <Link key={`${runId}-${index}`} to={`/runs/${runId}`} className="text-accent2 hover:underline">
                            {compactId(runId, 8)}
                          </Link>
                        ) : null
                      })}
                    </div>
                  )}
                </PropertyGroup>
              )}

              <PropertyGroup title={t('task.relations')}>
                <Property label={t('task.parent')}>
                  <Select size="sm" ariaLabel={t('task.parent')} value={task.parentId ?? ''} onChange={(chosen) => setParent.mutate(chosen)}>
                    <option value="">{t('common.none')}</option>
                    {otherTasks.map((item) => <option key={item.id} value={item.id}>{item.title}</option>)}
                  </Select>
                </Property>
                {(children?.items ?? []).length > 0 && (
                  <Property label={t('task.subtasks')}>
                    {(children?.items ?? []).map((child) => (
                      <Link key={child.id} to={`/tasks/${child.id}`} title={child.title} className="block w-full truncate text-accent2 hover:underline">
                        {child.title}
                      </Link>
                    ))}
                  </Property>
                )}
                <Property label={t('task.dependsOn')}>
                  {(dependencies?.items ?? []).map((dep) => (
                    <div key={dep.id} className="flex w-full items-center gap-1">
                      <Link to={`/tasks/${dep.id}`} title={dep.title} className="min-w-0 flex-1 truncate text-accent2 hover:underline">
                        {dep.title}
                      </Link>
                      <Button size="icon-xs" variant="ghost" className="hover:text-err" title={t('common.remove')} aria-label={`${t('common.remove')} ${dep.title}`} onClick={() => removeDependency.mutate(dep.id)}>
                        <X className="h-3 w-3" />
                      </Button>
                    </div>
                  ))}
                  <Select size="sm" ariaLabel={t('task.dependsOn')} value="" disabled={addDependency.isPending} onChange={(chosen) => chosen && addDependency.mutate(chosen)}>
                    <option value="">{t('task.addDependency')}</option>
                    {otherTasks
                      .filter((item) => !dependencies?.items.some((dep) => dep.id === item.id))
                      .map((item) => <option key={item.id} value={item.id}>{item.title}</option>)}
                  </Select>
                  {addDependency.error && <p role="alert" className="w-full text-xs text-err">{errorMessage(addDependency.error)}</p>}
                </Property>
              </PropertyGroup>

              {(taskAttachments?.items ?? []).length > 0 && (
                <PropertyGroup title={<>{t('task.attachments')} <span className="text-dim">{taskAttachments?.items.length}</span></>}>
                  {(taskAttachments?.items ?? []).map((attachment) => (
                    <a
                      key={attachment.id}
                      href={`/api/v1/tasks/${id}/attachments/${attachment.id}/content`}
                      target="_blank"
                      rel="noreferrer"
                      className="flex items-center gap-2 hover:text-accent2"
                    >
                      <span className="min-w-0 flex-1 truncate">{attachment.name}</span>
                      <span className="text-xs text-muted">{attachment.author}</span>
                      <ExternalLink className="h-3 w-3 text-muted" />
                    </a>
                  ))}
                </PropertyGroup>
              )}

              <PropertyGroup title={t('task.teamNotes')}>
                <p className="text-xs text-dim">{t('task.teamNotesHint')}</p>
                {(notes?.items ?? []).length > 0 && (
                  <div className="max-h-80 space-y-2 overflow-y-auto">
                    {(notes?.items ?? []).map((note) => (
                      <div key={note.id} className="border-l-2 border-line2 pl-2">
                        <div className="flex gap-2 text-xs text-muted">
                          <span>{note.author}</span>
                          <Ago at={note.createdAt} />
                        </div>
                        <Markdown className="mt-0.5 text-sm">{note.body}</Markdown>
                      </div>
                    ))}
                  </div>
                )}
                <form
                  className="flex gap-2"
                  onSubmit={(e) => {
                    e.preventDefault()
                    if (noteBody.trim()) addNote.mutate()
                  }}
                >
                  <Input className="h-7" value={noteBody} onChange={(e) => setNoteBody(e.target.value)} placeholder={t('task.notePlaceholder')} />
                  <Button type="submit" size="sm" disabled={!noteBody.trim() || addNote.isPending}>
                    {t('common.add')}
                  </Button>
                </form>
              </PropertyGroup>

              <details className="group px-3 py-3">
                <summary className="flex cursor-pointer list-none items-center gap-1 text-xs font-medium text-muted hover:text-fg [&::-webkit-details-marker]:hidden">
                  <ChevronRight className="h-3 w-3 transition-transform group-open:rotate-90" />
                  {t('task.info')}
                </summary>
                <div className="mt-2">
                  <Property label={t('meta.provider')}><SourceName source={task.provider} /></Property>
                  {sourceProjectName && (
                    <Property label={t('meta.project')}>
                      <span title={sourceProjectName === task.instance ? task.instance : `${sourceProjectName} · ${task.instance}`}>{sourceProjectName}</span>
                    </Property>
                  )}
                  {workspaceName && <Property label={t('nav.workspace')}><span title={task.workspaceId}>{workspaceName}</span></Property>}
                  <Property label={t('meta.type')}>{task.workType}</Property>
                  {readableWorkId(task.workId) && <Property label={t('meta.id')} mono><span className="break-all">{readableWorkId(task.workId)}</span></Property>}
                  {!isLocalTask && (
                    <>
                      <Property label={t('meta.author')}>{task.author || '—'}</Property>
                      <Property label={t('meta.revision')} mono>{task.revision ? compactId(task.revision, 12) : '—'}</Property>
                      <Property label={t('meta.synced')}>{formatDateTime(task.syncedAt)}</Property>
                    </>
                  )}
                  <Property label={t('meta.runs')}>
                    {t('tasks.runsSummary', { succeeded: task.succeededRuns, active: task.activeRuns, failed: task.failedRuns })}
                  </Property>
                  <Property label="Tokens">
                    {runs.reduce((sum, run) => sum + (run.inputTokens ?? 0) + (run.outputTokens ?? 0), 0).toLocaleString()}
                  </Property>
                </div>
              </details>
            </Properties>
          </div>
        </>
      )}
    </div>
  )
}
