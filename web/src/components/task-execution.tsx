import { Link } from 'react-router-dom'
import type { Task, TaskExecution } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { age, cn } from '../lib/utils'

const STATE: Record<TaskExecution['state'], { className: string; dot: string }> = {
  needs_you: { className: 'text-warn', dot: 'bg-warn' },
  running: { className: 'text-info', dot: 'bg-info animate-pulse' },
  queued: { className: 'text-muted', dot: 'bg-muted' },
  failed: { className: 'text-err', dot: 'bg-err' },
  to_review: { className: 'text-ok', dot: 'bg-ok' },
  skipped: { className: 'text-muted', dot: 'bg-muted' },
}

// where is the page on which the person does something about it.
function where(task: Task, execution: TaskExecution): string {
  // The task has the result beside the button that closes it.
  if (execution.state === 'to_review' || execution.state === 'skipped' || execution.reason === 'handed_back') return `/tasks/${task.id}`
  if (execution.reason === 'confirm') return `/tasks/${task.id}#decision`
  if (execution.reason === 'question' && execution.sessionId) return `/sessions/${execution.sessionId}`
  return execution.runId ? `/runs/${execution.runId}` : `/tasks/${task.id}`
}

/** Where agents are with a task: what it waits for, or the machine it runs on and for how long. */
export function TaskExecutionState({ task, link = true, className }: { task: Task; link?: boolean; className?: string }) {
  const { t } = useI18n()
  const execution = task.execution
  if (!execution) return link ? <span data-none className="text-dim">—</span> : null
  const { className: tint, dot } = STATE[execution.state]
  const label = execution.reason ? t(`attention.${execution.reason}`) : ''
  const detail = [label, execution.note, execution.machineName, age(execution.since)].filter(Boolean).join(' · ')
  const body = (
    <>
      <span className={cn('flex items-center gap-1.5 font-medium', tint)}>
        <span className={cn('h-1.5 w-1.5 shrink-0 rounded-full', dot)} />
        <span className="truncate">{t(`execution.${execution.state}`)}</span>
      </span>
      <span className="mt-0.5 block truncate text-xs text-muted">{detail}</span>
    </>
  )
  const box = cn('block min-w-0 text-sm', className)
  if (!link) return <span className={box} title={detail}>{body}</span>
  return (
    <Link to={where(task, execution)} className={cn(box, 'rounded hover:underline')} title={detail}>
      {body}
    </Link>
  )
}

/** The same state on one line, for a task's header: a pulsing dot while it runs. */
export function TaskExecutionInline({ task }: { task: Task }) {
  const { t } = useI18n()
  const execution = task.execution
  if (!execution) return null
  const { className: tint, dot } = STATE[execution.state]
  const label = execution.reason ? t(`attention.${execution.reason}`) : ''
  const detail = [label, execution.note, execution.machineName, age(execution.since)].filter(Boolean).join(' · ')
  return (
    <Link
      to={where(task, execution)}
      title={detail}
      className={cn('inline-flex min-w-0 items-center gap-1.5 rounded text-sm font-medium hover:underline', tint)}
    >
      <span className={cn('h-1.5 w-1.5 shrink-0 rounded-full', dot)} />
      <span className="shrink-0">{t(`execution.${execution.state}`)}</span>
      {detail && <span className="min-w-0 max-w-[40rem] truncate font-normal text-muted">{detail}</span>}
    </Link>
  )
}
