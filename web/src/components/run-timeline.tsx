import { useEffect, useRef } from 'react'
import { Check, ChevronRight, TerminalSquare, X } from 'lucide-react'
import type { TimelineRow, TimelineStep } from '../lib/api'
import { failureOf } from '../lib/failure'
import { useI18n, type TFunction, formatTime } from '../lib/i18n'
import { cn } from '../lib/utils'
import { PlanSteps } from './direct-activity'
import { Markdown } from './markdown'
import { clock, statusLabel } from './status'
import { useSourceName } from './source'

/** What happened in a run, oldest first. */
export function RunTimeline({ rows, live, machineName }: { rows: TimelineRow[]; live: boolean; machineName: (id: string) => string }) {
  const { t } = useI18n()
  const sourceName = useSourceName()
  const ref = useRef<HTMLDivElement>(null)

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
            {row.kind === 'plan' && <PlanSteps steps={row.plan} />}
            {row.kind === 'event' && (
              <p className={cn('break-words text-sm', row.event.bad ? 'text-err' : 'text-muted')}>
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

function Steps({ steps }: { steps: TimelineStep[] }) {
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

function eventText(ev: Extract<TimelineRow, { kind: 'event' }>['event'], t: TFunction, machineName: (id: string) => string, sourceName: (id: string) => string): string {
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
    case 'run.outcome':
      return t(`runs.ev.outcome.${s('outcome') === 'handed_back' ? 'handedBack' : s('outcome') === 'skipped' ? 'skipped' : 'done'}`, { reason: s('reason') })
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
