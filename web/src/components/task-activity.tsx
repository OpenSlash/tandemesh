import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, ChevronDown, ChevronRight, Copy, FileDiff, GitBranch, Loader2 } from 'lucide-react'
import { api, type ExternalComment, type Run, type TaskActivityItem, type Worktree } from '../lib/api'
import { useI18n, type TFunction, formatDateTime } from '../lib/i18n'
import { Ago } from './ago'
import { Markdown } from './markdown'
import { useLiveTranscript, useTypewriter } from '../lib/live-transcript'
import { StatusBadge, roleLabel, statusLabel } from './status'
import { AgentName } from './agent-name'
import { AgentFace, PersonFace } from './assignees'
import { SourceName } from './source'
import { resolutionText } from './task-execution-panel'
import { RunDiff } from './task-diff-panel'
import { Drawer } from './ui/drawer'
import { Button } from './ui/button'

const DONE = ['succeeded', 'failed', 'cancelled']

// What is worth a line of its own. How a run began and ended is on the run.
const NOTED = new Set([
  'task.imported', 'task.status', 'task.assignee', 'task.dispatch', 'task.note', 'task.gate.created', 'task.gate.resolved',
  'task.dispatch.completed', 'task.promoted', 'run.error', 'run.lease_expired', 'run.interrupted', 'run.resumed',
  'approval.requested',
])

type Named = (id?: string) => string

type Row =
  | { at: number; kind: 'event'; event: TaskActivityItem }
  | { at: number; kind: 'run'; run: Run }
  | { at: number; kind: 'comment'; comment: Said }

/** A comment, said in Tandemesh or on the task's platform. */
type Said = { author: string; body: string; ts: string; provider?: string; outbound?: boolean }

export type ActivityOrder = 'asc' | 'desc'

/**
 * A task's story: what people said here and on its platform, what they
 * decided, and what each run did, in the order chosen.
 */
export function TaskActivity({ taskId, runs, agentName, groupName, provider, sourceUrl, order = 'asc' }: {
  taskId: string
  runs: Run[]
  agentName: Named
  groupName?: Named
  /** The task's platform; its comments join the story. */
  provider?: string
  /** The task on its platform, where images there can be seen. */
  sourceUrl?: string
  order?: ActivityOrder
}) {
  const { t } = useI18n()
  const { data } = useQuery({
    queryKey: ['task-activity', taskId],
    queryFn: () => api.taskActivity(taskId, 500, undefined, 'milestones'),
    refetchInterval: 4000,
  })
  const { data: platform } = useQuery({
    queryKey: ['task-platform-comments', taskId],
    queryFn: () => api.listPlatformComments(taskId),
    enabled: Boolean(provider),
    refetchInterval: 15000,
  })
  const { data: worktreeData } = useQuery({
    queryKey: ['task-worktrees', taskId],
    queryFn: () => api.worktrees({ taskId }),
    refetchInterval: 15000,
  })
  const worktrees = new Map((worktreeData?.worktrees ?? []).map((w) => [w.runId, w]))
  const items = data?.items ?? []
  const events = items.filter((item) => NOTED.has(item.type))
  const newest = runs.reduce<Run | undefined>((a, b) => (a && a.createdAt > b.createdAt ? a : b), undefined)
  // Starting an agent and its dispatch finishing are what the run's own row
  // shows; the row names who started it instead of a line of its own.
  const runIds = new Set(runs.map((run) => run.id))
  const startedBy = new Map<string, string>()
  const dispatchRun = new Map<string, string>()
  for (const e of events) {
    const runId = String(e.payload?.runId ?? '')
    if (e.type === 'task.dispatch' && runIds.has(runId)) {
      startedBy.set(runId, e.actor ?? '')
      dispatchRun.set(String(e.payload?.dispatchId ?? ''), runId)
    }
  }
  const onARun = (e: TaskActivityItem) =>
    (e.type === 'task.dispatch' && runIds.has(String(e.payload?.runId ?? ''))) ||
    (e.type === 'task.dispatch.completed' && dispatchRun.has(String(e.payload?.dispatchId ?? '')))
  const rows: Row[] = [
    ...events.filter((e) => !e.runId && !onARun(e)).map((event): Row => ({ at: Date.parse(event.ts), kind: 'event', event })),
    ...runs.map((run): Row => ({ at: Date.parse(run.createdAt), kind: 'run', run })),
    ...items
      .filter((item) => item.type === 'task.comment')
      .map((item): Row => ({
        at: Date.parse(item.ts),
        kind: 'comment',
        comment: { author: String(item.payload?.author ?? item.actor ?? ''), body: String(item.payload?.body ?? ''), ts: item.ts },
      })),
    ...(platform?.items ?? []).map((c: ExternalComment): Row => ({
      at: Date.parse(c.createdAt),
      kind: 'comment',
      comment: { author: c.author, body: c.body, ts: c.createdAt, provider: c.provider, outbound: c.direction === 'outbound' },
    })),
  ].sort((a, b) => (order === 'asc' ? a.at - b.at : b.at - a.at))
  if (rows.length === 0) return <p className="px-3 py-6 text-center text-[12px] text-muted">{t('task.activityEmpty')}</p>
  return (
    <div className="select-text divide-y divide-line/60">
      {rows.map((row, i) =>
        row.kind === 'run' ? (
          <RunEntry
            key={row.run.id}
            taskId={taskId}
            run={row.run}
            worktree={worktrees.get(row.run.id)}
            agentName={agentName}
            events={events.filter((e) => e.runId === row.run.id)}
            startedBy={startedBy.get(row.run.id)}
            startOpen={row.run.id === newest?.id || !DONE.includes(row.run.status)}
          />
        ) : row.kind === 'comment' ? (
          <CommentEntry key={`comment-${row.comment.ts}-${i}`} comment={row.comment} sourceUrl={sourceUrl} />
        ) : (
          <EventLine key={`${row.event.type}-${row.event.ts}-${i}`} item={row.event} agentName={agentName} groupName={groupName} className="px-3 py-1.5" />
        ),
      )}
    </div>
  )
}

/** One comment: who said it, where, and what. */
function CommentEntry({ comment, sourceUrl }: { comment: Said; sourceUrl?: string }) {
  const { t } = useI18n()
  const { data: me } = useQuery({ queryKey: ['me'], queryFn: () => api.me() })
  // Comments kept here before they carried a name say "human"; all are yours.
  const yours = comment.outbound || (!comment.provider && (comment.author === 'human' || comment.author === me?.name))
  // A local install's own user is the id "me", not a name: say "you" in the
  // reader's language instead.
  const own = me?.name && me.name !== 'me' ? me.name : t('task.commentByYou')
  const name = (yours ? own : comment.author) || '—'
  return (
    <div className="flex gap-2 px-3 py-2">
      <PersonFace name={name} member={!comment.provider} mine={yours} title={yours ? t('task.commentByYou') : name} />
      <div className="min-w-0 flex-1">
      <div className="flex items-center gap-2 text-[10.5px] text-muted">
        <span className="font-medium text-fg/80">{name}</span>
        {comment.provider && (
          <span className="rounded bg-panel2 px-1.5 py-0.5">
            <SourceName source={comment.provider} />
          </span>
        )}
        <span className="text-muted/70"><Ago at={comment.ts} /></span>
      </div>
      <Markdown className="mt-1 text-[12px]" source={comment.provider ? { provider: comment.provider, url: sourceUrl } : undefined}>{comment.body}</Markdown>
      </div>
    </div>
  )
}

/** Who a task went to, and by what: a person, a rule, an automation or the platform. */
function AssigneeText({ item, agentName, groupName }: { item: TaskActivityItem; agentName: Named; groupName?: Named }) {
  const { t } = useI18n()
  const p = item.payload ?? {}
  const agent = String(p.agentId ?? '')
  const group = String(p.groupId ?? '')
  const member = String(p.memberId ?? '')
  const login = String(p.assignee ?? '')
  const to = agent
    ? agentName(agent)
    : group
      ? (groupName?.(group) ?? group)
      : member === 'me'
        ? t('task.commentByYou')
        : login || member || t('act.unassigned')
  const name = String(p.viaName ?? '')
  return (
    <span className="ml-1.5 text-fg/70">
      → <span className="text-fg/80">{to}</span>
      {p.via === 'platform' && (
        <span className="ml-1.5 text-muted">{t('act.viaPlatform')} <SourceName source={String(p.provider ?? '')} /></span>
      )}
      {p.via === 'rule' && <span className="ml-1.5 text-muted">{t('act.viaRule', { name })}</span>}
      {p.via === 'automation' && <span className="ml-1.5 text-muted">{t('act.viaAutomation', { name })}</span>}
    </span>
  )
}

function EventLine({ item, agentName, groupName, className }: { item: TaskActivityItem; agentName: Named; groupName?: Named; className?: string }) {
  const { t } = useI18n()
  const { data: me } = useQuery({ queryKey: ['me'], queryFn: () => api.me() })
  // Older entries name the user "human"; all of them are you.
  const yours = item.actor === 'human' || (Boolean(me?.name) && item.actor === me?.name)
  const who = item.agentId ? <AgentName id={item.agentId} /> : yours ? t('task.commentByYou') : item.actor
  return (
    <p className={className}>
      <span className="break-words text-[12px] text-muted">
        <span className="mr-2 text-[10.5px] text-muted/70"><Ago at={item.ts} /></span>
        {labelOr(t, `act.${item.type}`, item.type)}
        {who && <span className="ml-1.5 text-fg/80">{who}</span>}
        {item.type === 'task.assignee'
          ? <AssigneeText item={item} agentName={agentName} groupName={groupName} />
          : <span className="ml-1.5 text-fg/70">{eventText(item, t, agentName)}</span>}
      </span>
    </p>
  )
}

/** One run: what the agent answered, with the steps it took folded away. */
function RunEntry({ taskId, run, worktree, agentName, events, startOpen, startedBy }: {
  taskId: string
  run: Run
  /** Where the run worked, when it had a worktree of its own. */
  worktree?: Worktree
  agentName: Named
  events: TaskActivityItem[]
  startOpen: boolean
  /** Who started the run, when someone did. */
  startedBy?: string
}) {
  const { t } = useI18n()
  const [chosen, setChosen] = useState<boolean>()
  const [diffOpen, setDiffOpen] = useState(false)
  const [stepsOpen, setStepsOpen] = useState(false)
  const open = chosen ?? startOpen
  const stat = run.diffStat
  const { data } = useQuery({
    // A finished run's transcript differs from its last one while running.
    queryKey: ['run-transcript', run.id, run.status],
    queryFn: () => api.runTranscript(run.id),
    // A running run is read from its event stream instead.
    enabled: open && DONE.includes(run.status),
  })
  const running = !DONE.includes(run.status)
  const live = useLiveTranscript(run.id, open && running)
  const items = (running && live) || data?.items || live || []
  const answer = items.filter((b) => b.kind.startsWith('message')).map((b) => b.text).join('').trim()
  const thoughts = items.filter((b) => b.kind === 'thought').map((b) => b.text).join('\n\n').trim()
  const tools = items.filter((b) => b.kind === 'tool')
  const typed = useTypewriter(answer, running)
  const Chevron = open ? ChevronDown : ChevronRight
  return (
    <div className="px-3 py-2">
      <div className="flex items-center gap-2 text-[12px]">
        <button className="flex min-w-0 flex-1 items-center gap-2 text-left" aria-expanded={open} onClick={() => setChosen(!open)}>
          <AgentFace id={run.agentId} />
          <span className="truncate font-medium">{agentName(run.agentId)}</span>
          {run.role && <span className="shrink-0 text-[10.5px] text-muted">{roleLabel(t, run.role)}</span>}
          {run.variantLabel && (
            <span className="shrink-0 rounded bg-accent/10 px-1.5 py-0.5 text-[10px] text-accent2">
              {run.variantLabel}
            </span>
          )}
          <span className="shrink-0 text-[10.5px] text-muted/70"><Ago at={run.createdAt} /></span>
          {startedBy && <span className="truncate text-[10.5px] text-muted/70">{t('task.startedBy', { who: startedBy === 'me' ? t('task.commentByYou') : startedBy })}</span>}
        </button>
        {stat && (
          <button
            className="inline-flex shrink-0 items-center gap-1 rounded px-1.5 py-0.5 text-[10.5px] text-muted hover:bg-panel2 hover:text-fg"
            title={t('diff.view')}
            onClick={() => setDiffOpen(true)}
          >
            <FileDiff className="h-3 w-3" />
            {t('diff.files', { count: stat.files })}
            <span className="text-ok">+{stat.additions}</span>
            <span className="text-err">−{stat.deletions}</span>
          </button>
        )}
        <StatusBadge status={run.status} />
        <button
          className="shrink-0 rounded p-0.5 text-muted hover:bg-panel2 hover:text-fg"
          aria-expanded={open}
          aria-label={open ? t('common.collapse') : t('common.expand')}
          onClick={() => setChosen(!open)}
        >
          <Chevron className="h-3.5 w-3.5" />
        </button>
        <Link to={`/runs/${run.id}`} className="shrink-0 text-[11px] text-accent2 hover:underline">{t('task.openRun')}</Link>
      </div>
      {open && (
        <div className="mt-2 space-y-2 pl-8 text-[12px]">
          {events.map((e, i) => <EventLine key={i} item={e} agentName={agentName} />)}
          {worktree && <WorktreeLine worktree={worktree} taskId={taskId} />}
          {run.errorMessage && <p className="break-words text-err">{run.errorMessage}</p>}
          {(tools.length > 0 || thoughts || running) && (
            <div className="text-muted">
              <button
                className="inline-flex items-center gap-1 text-[11px] hover:text-fg"
                aria-expanded={stepsOpen}
                onClick={() => setStepsOpen(!stepsOpen)}
              >
                {stepsOpen ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
                {running ? (
                  <>
                    <Loader2 className="h-3 w-3 animate-spin text-accent2" />
                    {t('task.stepsRunning')}
                    {tools.length > 0 && <span className="text-muted/70">· {tools.length}</span>}
                  </>
                ) : (
                  t('task.steps', { count: tools.length })
                )}
              </button>
              {stepsOpen && (
                <div className="mt-1 max-h-72 space-y-1 overflow-y-auto pl-4">
                  {tools.map((b) => <p key={b.seq} className="truncate font-mono text-[10.5px]" title={b.text}>{b.text}</p>)}
                  {thoughts && <Markdown className="text-[11px] italic text-muted">{thoughts}</Markdown>}
                </div>
              )}
            </div>
          )}
          {answer ? (
            <div className="group">
              <Markdown>{typed}</Markdown>
              <div className="mt-1 flex justify-end">
                <CopyButton text={answer} />
              </div>
            </div>
          ) : (
            data && !run.errorMessage && !running && <p className="text-muted">{t('task.noAnswer')}</p>
          )}
        </div>
      )}
      {stat && (
        <Drawer
          open={diffOpen}
          onOpenChange={setDiffOpen}
          className="w-[920px]"
          title={<>{t('diff.title')} · <AgentName id={run.agentId} /></>}
          description={<>{formatDateTime(run.createdAt)} · {t('diff.files', { count: stat.files })} <span className="text-ok">+{stat.additions}</span> <span className="text-err">−{stat.deletions}</span></>}
        >
          <RunDiff taskId={taskId} run={run} />
        </Drawer>
      )}
    </div>
  )
}

/** The worktree a run worked in: its branch, and freeing it once it is done with. */
function WorktreeLine({ worktree, taskId }: { worktree: Worktree; taskId: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const refresh = () => void qc.invalidateQueries({ queryKey: ['task-worktrees', taskId] })
  const archive = useMutation({ mutationFn: () => api.archiveWorktree(worktree.id), onSuccess: refresh })
  const cleanup = useMutation({ mutationFn: () => api.cleanupWorktree(worktree.id), onSuccess: refresh })
  const archived = worktree.status === 'archived'
  return (
    <div className="flex items-center gap-2 text-[11px] text-muted">
      <GitBranch className="h-3.5 w-3.5 shrink-0" />
      <span className="truncate font-mono" title={worktree.path}>{worktree.branch}</span>
      <span className="shrink-0 text-muted/70">{worktree.status}</span>
      <span className="ml-auto flex shrink-0 gap-1">
        {!archived && (
          <Button size="sm" variant="ghost" disabled={archive.isPending} onClick={() => archive.mutate()}>{t('task.archiveWorktree')}</Button>
        )}
        {archived && (
          <Button size="sm" variant="ghost" disabled={cleanup.isPending} onClick={() => cleanup.mutate()}>{t('task.cleanupWorktree')}</Button>
        )}
      </span>
    </div>
  )
}

function CopyButton({ text }: { text: string }) {
  const { t } = useI18n()
  const [copied, setCopied] = useState(false)
  return (
    <button
      type="button"
      title={t('common.copy')}
      className="rounded border border-line bg-panel p-1 text-muted hover:text-fg"
      onClick={() => {
        void navigator.clipboard.writeText(text)
        setCopied(true)
        window.setTimeout(() => setCopied(false), 1200)
      }}
    >
      {copied ? <Check className="h-3.5 w-3.5 text-ok" /> : <Copy className="h-3.5 w-3.5" />}
    </button>
  )
}

// labelOr is the translation under key, or fallback where there is none.
function labelOr(t: TFunction, key: string, fallback: string): string {
  const label = t(key)
  return label === key ? fallback : label
}

function eventText(item: TaskActivityItem, t: TFunction, agentName: Named): string {
  const p = item.payload ?? {}
  switch (item.type) {
    case 'task.status':
      return `${statusLabel(t, String(p.from ?? ''))} → ${statusLabel(t, String(p.to ?? ''))}`
    case 'task.note':
      return String(p.body ?? '')
    case 'task.dispatch':
      return p.role
        ? t('task.actDispatchedRole', { agent: agentName(String(p.agent ?? 'agent')), role: roleLabel(t, String(p.role)) })
        : t('task.actDispatched', { agent: agentName(String(p.agent ?? 'agent')) })
    case 'task.imported':
      return t('task.actImported', { provider: String(p.provider ?? 'source') })
    case 'approval.requested':
      return t('task.actNeedsApproval', { tool: String(p.tool ?? 'tool') })
    case 'run.error':
      return `${String(p.code ?? '')} ${String(p.message ?? '')}`
    case 'run.lease_expired':
    case 'run.interrupted':
      if (p.failed) return t('act.gaveUp')
      return p.reason === 'agent_idle' ? t('act.agentIdle') : ''
    case 'task.gate.created':
      return String(p.question ?? '').split('\n')[0]
    case 'task.gate.resolved':
      return resolutionText(String(p.resolution ?? ''), t).split('\n')[0]
    default:
      return ''
  }
}
