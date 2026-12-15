import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Check, ChevronDown, ChevronRight, Copy } from 'lucide-react'
import { api, type Run, type TaskActivityItem } from '../lib/api'
import { useI18n, type TFunction, formatDateTime } from '../lib/i18n'
import { Markdown } from './markdown'
import { StatusBadge, roleLabel, statusLabel } from './status'
import { AgentName } from './agent-name'

const DONE = ['succeeded', 'failed', 'cancelled']

// What is worth a line of its own. How a run began and ended is on the run.
const NOTED = new Set([
  'task.imported', 'task.status', 'task.dispatch', 'task.note', 'task.comment', 'task.gate.created', 'task.gate.resolved',
  'task.dispatch.completed', 'task.promoted', 'run.error', 'run.lease_expired', 'run.interrupted', 'run.resumed',
  'approval.requested',
])

type Named = (id?: string) => string

/** A task's story, oldest first: what people decided, and what each run did. */
export function TaskActivity({ taskId, runs, agentName }: { taskId: string; runs: Run[]; agentName: Named }) {
  const { t } = useI18n()
  const { data } = useQuery({
    queryKey: ['task-activity', taskId],
    queryFn: () => api.taskActivity(taskId, 500, undefined, 'milestones'),
    refetchInterval: 4000,
  })
  const events = (data?.items ?? []).filter((item) => NOTED.has(item.type))
  const newest = runs.reduce<Run | undefined>((a, b) => (a && a.createdAt > b.createdAt ? a : b), undefined)
  const rows = [
    ...events.filter((e) => !e.runId).map((event) => ({ at: Date.parse(event.ts), event, run: undefined })),
    ...runs.map((run) => ({ at: Date.parse(run.createdAt), event: undefined, run })),
  ].sort((a, b) => a.at - b.at)
  if (rows.length === 0) return <p className="px-3 py-6 text-center text-[12px] text-muted">{t('task.activityEmpty')}</p>
  return (
    <div className="select-text divide-y divide-line/60">
      {rows.map(({ event, run }, i) =>
        run ? (
          <RunEntry
            key={run.id}
            run={run}
            agentName={agentName}
            events={events.filter((e) => e.runId === run.id)}
            startOpen={run.id === newest?.id || !DONE.includes(run.status)}
          />
        ) : (
          <EventLine key={`${event!.type}-${event!.ts}-${i}`} item={event!} agentName={agentName} className="px-3 py-1.5" />
        ),
      )}
    </div>
  )
}

function EventLine({ item, agentName, className }: { item: TaskActivityItem; agentName: Named; className?: string }) {
  const { t } = useI18n()
  const who = item.agentId ? <AgentName id={item.agentId} /> : item.actor
  return (
    <p className={className}>
      <span className="break-words text-[12px] text-muted">
        <span className="mr-2 text-[10.5px] text-muted/70">{formatDateTime(item.ts)}</span>
        {labelOr(t, `act.${item.type}`, item.type)}
        {who && <span className="ml-1.5 text-fg/80">{who}</span>}
        <span className="ml-1.5 text-fg/70">{eventText(item, t, agentName)}</span>
      </span>
    </p>
  )
}

/** One run: what the agent answered, with the steps it took folded away. */
function RunEntry({ run, agentName, events, startOpen }: { run: Run; agentName: Named; events: TaskActivityItem[]; startOpen: boolean }) {
  const { t } = useI18n()
  const [chosen, setChosen] = useState<boolean>()
  const open = chosen ?? startOpen
  const { data } = useQuery({
    // A finished run's transcript differs from its last one while running.
    queryKey: ['run-transcript', run.id, run.status],
    queryFn: () => api.runTranscript(run.id),
    enabled: open,
    refetchInterval: DONE.includes(run.status) ? false : 3000,
  })
  const items = data?.items ?? []
  const answer = items.filter((b) => b.kind.startsWith('message')).map((b) => b.text).join('').trim()
  const thoughts = items.filter((b) => b.kind === 'thought').map((b) => b.text).join('\n\n').trim()
  const tools = items.filter((b) => b.kind === 'tool')
  const Chevron = open ? ChevronDown : ChevronRight
  return (
    <div className="px-3 py-2">
      <div className="flex items-center gap-2 text-[12px]">
        <button className="flex min-w-0 flex-1 items-center gap-2 text-left" aria-expanded={open} onClick={() => setChosen(!open)}>
          <Chevron className="h-3.5 w-3.5 shrink-0 text-muted" />
          <AgentName id={run.agentId} className="font-medium" />
          {run.role && <span className="shrink-0 text-[10.5px] text-muted">{roleLabel(t, run.role)}</span>}
          {run.variantLabel && (
            <span className="shrink-0 rounded bg-accent/10 px-1.5 py-0.5 text-[10px] text-accent2">
              {run.variantLabel}
            </span>
          )}
          <span className="shrink-0 text-[10.5px] text-muted/70">{formatDateTime(run.createdAt)}</span>
        </button>
        <StatusBadge status={run.status} />
        <Link to={`/runs/${run.id}`} className="shrink-0 text-[11px] text-accent2 hover:underline">{t('task.openRun')}</Link>
      </div>
      {open && (
        <div className="mt-2 space-y-2 pl-5 text-[12px]">
          {events.map((e, i) => <EventLine key={i} item={e} agentName={agentName} />)}
          {run.errorMessage && <p className="break-words text-err">{run.errorMessage}</p>}
          {(tools.length > 0 || thoughts) && (
            <details className="text-muted">
              <summary className="cursor-pointer text-[11px]">{t('task.steps', { count: tools.length })}</summary>
              <div className="mt-1 max-h-72 space-y-1 overflow-y-auto">
                {tools.map((b) => <p key={b.seq} className="truncate font-mono text-[10.5px]" title={b.text}>{b.text}</p>)}
                {thoughts && <Markdown className="text-[11px] italic text-muted">{thoughts}</Markdown>}
              </div>
            </details>
          )}
          {answer ? (
            <div className="group">
              <Markdown>{answer}</Markdown>
              <div className="mt-1 flex justify-end">
                <CopyButton text={answer} />
              </div>
            </div>
          ) : (
            data && !run.errorMessage && <p className="text-muted">{t('task.noAnswer')}</p>
          )}
        </div>
      )}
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
    case 'task.comment':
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
    default:
      return ''
  }
}
