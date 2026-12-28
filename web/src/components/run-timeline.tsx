import { useEffect, useMemo, useRef } from 'react'
import { Check, ChevronRight, TerminalSquare, X } from 'lucide-react'
import type { RunEvent } from '../lib/api'
import { mergeMessageChunks } from '../lib/events'
import { failureOf } from '../lib/failure'
import { useI18n, type TFunction, formatTime } from '../lib/i18n'
import { cn } from '../lib/utils'
import { planSteps, type PlanStep } from '../lib/transcript'
import { PlanSteps } from './direct-activity'
import { Markdown } from './markdown'
import { clock, statusLabel } from './status'
import { useSourceName } from './source'

interface Step {
  seq: number
  kind: 'tool' | 'thought'
  text: string
  status?: string
  output?: string
}

type Row =
  | { kind: 'say'; seq: number; ts: string; text: string }
  | { kind: 'steps'; seq: number; ts: string; steps: Step[] }
  | { kind: 'plan'; seq: number; ts: string; steps: PlanStep[] }
  | { kind: 'told'; seq: number; ts: string; text: string; state: string }
  | { kind: 'event'; seq: number; ts: string; event: RunEvent }

// The events worth a line; the rest is the machinery's own bookkeeping.
const NOTED = new Set([
  'run.created', 'run.leased', 'workspace.ready', 'run.error', 'run.lease_expired', 'run.interrupted', 'run.resumed', 'run.retry_scheduled',
  'run.finished', 'run.cancelled', 'approval.requested', 'approval.expired',
  'writeback.done', 'writeback.failed', 'writeback.skipped', 'doc.written', 'doc.write_failed',
])
const BAD = new Set(['run.error', 'run.lease_expired', 'run.interrupted', 'run.retry_scheduled', 'approval.expired', 'writeback.failed', 'doc.write_failed'])

function rowsOf(events: RunEvent[]): Row[] {
  const rows: Row[] = []
  const tools = new Map<string, Step>()
  const told = new Map<string, Extract<Row, { kind: 'told' }>>()
  let plan: Extract<Row, { kind: 'plan' }> | undefined
  const streamed = events.some((e) => e.type === 'agent.message' && e.payload?.chunk === true && e.payload?.role !== 'thought')
  const step = (ev: RunEvent, s: Step) => {
    const last = rows[rows.length - 1]
    if (last?.kind === 'steps') last.steps.push(s)
    else rows.push({ kind: 'steps', seq: ev.seq, ts: ev.ts, steps: [s] })
  }
  for (const ev of mergeMessageChunks(events)) {
    const p = ev.payload ?? {}
    const text = String(p.text ?? '').trim()
    switch (ev.type) {
      case 'agent.message':
      case 'agent.message.complete': {
        // A streamed reply is recorded once more as a whole.
        if (!text || text.startsWith('prompt finished:') || (ev.type === 'agent.message.complete' && streamed)) break
        if (p.role === 'thought') step(ev, { seq: ev.seq, kind: 'thought', text })
        else rows.push({ kind: 'say', seq: ev.seq, ts: ev.ts, text })
        break
      }
      case 'tool.call': {
        const s: Step = { seq: ev.seq, kind: 'tool', text: [p.name, p.args].filter(Boolean).join(' ') }
        if (p.toolCallId) tools.set(String(p.toolCallId), s)
        step(ev, s)
        break
      }
      case 'tool.result': {
        const s = tools.get(String(p.toolCallId ?? ''))
        if (!s) break
        s.status = String(p.status ?? '')
        const output = String(p.output ?? '').trim()
        // The agent's own JSON, which older daemons recorded, says nothing to a reader.
        if (output && !/^\[\{"type":"(terminal|diff)"/.test(output)) s.output = output
        break
      }
      case 'run.message': {
        const row = { kind: 'told' as const, seq: ev.seq, ts: ev.ts, text, state: 'pending' }
        told.set(String(p.id), row)
        rows.push(row)
        break
      }
      case 'run.message_delivered':
      case 'run.message_missed': {
        const row = told.get(String(p.id))
        if (row) row.state = ev.type === 'run.message_delivered' ? 'delivered' : `missed.${String(p.reason ?? 'late')}`
        break
      }
      case 'agent.plan': {
        const steps = planSteps(p)
        if (!steps.length) break
        // Each plan is whole and replaces the one before.
        if (plan) plan.steps = steps
        else rows.push((plan = { kind: 'plan', seq: ev.seq, ts: ev.ts, steps }))
        break
      }
      default:
        if (NOTED.has(ev.type)) rows.push({ kind: 'event', seq: ev.seq, ts: ev.ts, event: ev })
    }
  }
  return rows
}

/** The agent's last words: what came of the run. */
export function runResult(events: RunEvent[]): string {
  const said = rowsOf(events).filter((r) => r.kind === 'say')
  return said[said.length - 1]?.text ?? ''
}

/** What happened in a run, oldest first. */
export function RunTimeline({ events, live, machineName }: { events: RunEvent[]; live: boolean; machineName: (id: string) => string }) {
  const { t } = useI18n()
  const sourceName = useSourceName()
  const ref = useRef<HTMLDivElement>(null)
  const rows = useMemo(() => rowsOf(events), [events])

  // Follow a running one; a finished one is read from the start.
  useEffect(() => {
    const el = ref.current
    if (el && live) el.scrollTop = el.scrollHeight
  }, [rows, live])

  if (rows.length === 0) {
    return <div className="flex h-[320px] items-center justify-center text-sm text-muted">{t('runs.waitingEvents')}</div>
  }
  return (
    <div ref={ref} className={cn(live && 'max-h-[640px] overflow-y-auto')}>
      {rows.map((row) => (
        <div key={row.seq} className="flex gap-3 border-b border-line/60 px-3 py-2 last:border-0">
          <span className="w-[64px] shrink-0 pt-0.5 text-xs tabular-nums text-dim">
            {formatTime(row.ts, { hour12: false })}
          </span>
          <div className="min-w-0 flex-1">
            {row.kind === 'say' && <Markdown>{row.text}</Markdown>}
            {row.kind === 'told' && (
              <div className="rounded-md border border-line bg-panel2 px-2.5 py-1.5">
                <p className="whitespace-pre-wrap break-words text-sm text-fg">{row.text}</p>
                <p className={cn('mt-0.5 text-xs', row.state.startsWith('missed') ? 'text-warn' : 'text-muted')}>{t(`runs.told.${row.state}`)}</p>
              </div>
            )}
            {row.kind === 'steps' && <Steps steps={row.steps} />}
            {row.kind === 'plan' && <PlanSteps steps={row.steps} />}
            {row.kind === 'event' && (
              <p className={cn('break-words text-sm', BAD.has(row.event.type) ? 'text-err' : 'text-muted')}>
                {eventText(row.event, t, machineName, sourceName)}
                {row.event.type === 'doc.written' && typeof row.event.payload?.url === 'string' && /^https?:\/\//.test(row.event.payload.url) && (
                  <>
                    {' '}
                    <a className="text-accent2 hover:underline" href={row.event.payload.url} target="_blank" rel="noreferrer">
                      {String(row.event.payload.title || row.event.payload.url)}
                    </a>
                  </>
                )}
              </p>
            )}
          </div>
        </div>
      ))}
    </div>
  )
}

function Steps({ steps }: { steps: Step[] }) {
  const { t } = useI18n()
  const tools = steps.filter((s) => s.kind === 'tool')
  const failed = tools.filter((s) => s.status === 'failed').length
  return (
    <details className="group/steps text-sm text-muted">
      <summary className="flex cursor-pointer list-none items-center gap-1.5 hover:text-fg">
        <ChevronRight className="h-3.5 w-3.5 shrink-0 transition-transform group-open/steps:rotate-90" />
        <span className="shrink-0">{tools.length > 0 ? t('runs.steps', { count: tools.length }) : t('session.thought')}</span>
        {failed > 0 && <span className="shrink-0 text-err">{t('runs.stepsFailed', { count: failed })}</span>}
        <span className="truncate font-mono text-xs text-dim">{tools[0]?.text}</span>
      </summary>
      <div className="mt-1.5 space-y-1 pl-5">
        {steps.map((s) =>
          s.kind === 'thought' ? (
            <Markdown key={s.seq} className="text-xs italic text-muted">{s.text}</Markdown>
          ) : (
            <details key={s.seq}>
              <summary className="flex cursor-pointer list-none items-center gap-1.5 hover:text-fg">
                <ToolStatus status={s.status} />
                <span className="truncate font-mono text-xs">{s.text}</span>
              </summary>
              <pre className="mt-1 max-h-72 overflow-auto whitespace-pre-wrap break-words rounded-md bg-panel2 p-2 font-mono text-xs">
                {s.text}
                {s.output && `\n\n${s.output}`}
              </pre>
            </details>
          ),
        )}
      </div>
    </details>
  )
}

function ToolStatus({ status }: { status?: string }) {
  if (status === 'failed') return <X className="h-3 w-3 shrink-0 text-err" />
  if (status === 'completed') return <Check className="h-3 w-3 shrink-0 text-ok" />
  return <TerminalSquare className="h-3 w-3 shrink-0" />
}

function eventText(ev: RunEvent, t: TFunction, machineName: (id: string) => string, sourceName: (id: string) => string): string {
  const p = ev.payload ?? {}
  const s = (key: string) => String(p[key] ?? '')
  switch (ev.type) {
    case 'run.leased':
      return t('runs.evLeased', { machine: machineName(s('machine')) })
    case 'workspace.ready':
      return p.branch ? t('runs.evBranch', { branch: s('branch') }) : t('runs.evWorkdir', { path: s('path') })
    case 'run.finished':
      return t('runs.evFinished', { status: statusLabel(t, s('status')) })
    case 'run.retry_scheduled':
      return [
        t('runs.retryWaiting', { count: s('retry'), time: clock(s('at')) }),
        failureOf(t, s('code')) && t('runs.retryReason', { reason: failureOf(t, s('code'))!.title }),
      ].filter(Boolean).join(' ')
    case 'run.error':
      return t('runs.evError', { message: [s('code'), s('message')].filter(Boolean).join(' ') })
    case 'approval.requested':
      return t('runs.evApproval', { tool: s('tool') })
    case 'doc.written':
      return t(s('action') === 'append' ? 'runs.ev.doc.appended' : 'runs.ev.doc.written', { provider: sourceName(s('provider')) })
    case 'doc.write_failed':
      return `${t('runs.ev.doc.write_failed', { provider: sourceName(s('provider')) })} (${s('error')})`
    case 'writeback.done':
    case 'writeback.failed':
    case 'writeback.skipped': {
      const text = t(`runs.ev.${ev.type}`, { provider: sourceName(s('provider')) })
      const why = s('error') || s('reason')
      return why ? `${text} (${why})` : text
    }
    default:
      return t(`runs.ev.${ev.type}`)
  }
}
