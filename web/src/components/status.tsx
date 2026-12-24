import { cn } from '../lib/utils'
import { formatTime, useI18n, type TFunction } from '../lib/i18n'
import type { Run, RunStatus } from '../lib/api'
import { Badge, type BadgeVariant } from './ui/badge'

const STATUS: Record<RunStatus, { labelKey: string; className: string; dot: string }> = {
  queued: { labelKey: 'status.queued', className: 'text-muted', dot: 'bg-muted' },
  leased: { labelKey: 'status.leased', className: 'text-warn', dot: 'bg-warn' },
  preparing: { labelKey: 'status.preparing', className: 'text-warn', dot: 'bg-warn' },
  running: { labelKey: 'status.running', className: 'text-accent2', dot: 'bg-accent2 animate-pulse' },
  waiting_approval: { labelKey: 'status.waiting_approval', className: 'text-warn', dot: 'bg-warn' },
  finalizing: { labelKey: 'status.finalizing', className: 'text-accent2', dot: 'bg-accent2' },
  succeeded: { labelKey: 'status.succeeded', className: 'text-ok', dot: 'bg-ok' },
  failed: { labelKey: 'status.failed', className: 'text-err', dot: 'bg-err' },
  cancelled: { labelKey: 'status.cancelled', className: 'text-muted', dot: 'bg-muted' },
}

// statusLabel translates a dynamic status value, falling back to the raw value
// when the status is not part of the dictionary.
export function statusLabel(t: TFunction, status: string): string {
  const key = `status.${status}`
  const label = t(key)
  return label === key ? status : label
}

// stepLabel names the state of work that is not an approval: a dispatch
// that is pending has only not started yet.
export function stepLabel(t: TFunction, status: string): string {
  return statusLabel(t, status === 'pending' ? 'queued' : status)
}

// roleLabel names a run's role in a group, falling back to the raw role.
export function roleLabel(t: TFunction, role: string): string {
  const key = `roles.${role}`
  const label = t(key)
  return label === key ? role : label
}

export function StatusBadge({ status }: { status: RunStatus }) {
  const { t } = useI18n()
  const s = STATUS[status] ?? STATUS.queued
  return (
    <span className={cn('inline-flex items-center gap-1.5 text-sm font-medium', s.className)}>
      <span className={cn('h-1.5 w-1.5 rounded-full', s.dot)} />
      {t(s.labelKey)}
    </span>
  )
}

/** The time of day, to the minute. */
export const clock = (at: string) => formatTime(at, { hour: '2-digit', minute: '2-digit' })

/** When a run whose agent's model failed is tried again. */
export function RetryChip({ run, className }: { run: Pick<Run, 'status' | 'retryAt'>; className?: string }) {
  const { t } = useI18n()
  if (run.status !== 'queued' || !run.retryAt) return null
  return (
    <Badge variant="warn" className={className}>
      {t('runs.retryAt', { time: clock(run.retryAt) })}
    </Badge>
  )
}

export function StatusDot({ status }: { status: RunStatus }) {
  const s = STATUS[status] ?? STATUS.queued
  return <span className={cn('h-1.5 w-1.5 rounded-full', s.dot)} />
}

const TASK_STATUS: Record<string, BadgeVariant> = { open: 'info', in_progress: 'warn', done: 'ok' }

/** A task's status as a pill tinted by state; unknown platform states stay grey. */
export function TaskStatusBadge({ status, className }: { status: string; className?: string }) {
  const { t } = useI18n()
  return (
    <Badge variant={TASK_STATUS[status] ?? 'outline'} className={cn('font-medium', status === 'cancelled' && 'bg-panel2/60 line-through', className)}>
      {statusLabel(t, status)}
    </Badge>
  )
}

/** The dot for a task status, for column headers. */
export function taskStatusDot(status: string): string {
  return { open: 'bg-info', in_progress: 'bg-warn', done: 'bg-ok' }[status] ?? 'bg-muted'
}
