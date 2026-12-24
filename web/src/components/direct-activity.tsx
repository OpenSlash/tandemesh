import { readActivity } from '../lib/directActivity'
import { useI18n } from '../lib/i18n'
import type { PlanStep } from '../lib/transcript'
import { cn } from '../lib/utils'

export function DirectActivity({ text }: { text: string }) {
  const { t } = useI18n()
  const activity = readActivity(text)
  if (!activity) return null
  const source = activity.source === 'acp' ? 'ACP' : activity.source === 'codex' ? 'Codex' : 'Native'
  if (activity.kind === 'plan') return <PlanSteps steps={activity.steps ?? []} source={source} className="ml-10" />
  return (
    <div className="ml-10 rounded-lg border border-line bg-panel/40 px-3 py-2 text-sm">
      <div className="flex flex-wrap items-baseline gap-2 text-muted">
        <span>{t(`activity.${activity.kind}`)} · {source}</span>
        <span className="break-all font-mono text-fg">{activity.title}</span>
        <span className={activity.status === 'failed' ? 'text-err' : ''}>{t(`activity.${activity.status}`)}</span>
        {activity.exitCode !== undefined && <span>{t('activity.exit')} {activity.exitCode}</span>}
      </div>
    </div>
  )
}

/** An agent's plan: how far it is, and each step with where it stands. */
export function PlanSteps({ steps, source, className }: {
  steps: { text: string; status: PlanStep['status'] | 'failed' | 'returned' | 'unknown' }[]
  source?: string
  className?: string
}) {
  const { t } = useI18n()
  if (!steps.length) return null
  return (
    <div className={cn('rounded-lg border border-line bg-panel/40 px-3 py-2 text-sm', className)}>
      <div className="flex flex-wrap items-baseline gap-2 text-muted">
        <span>{t('activity.plan')}{source && ` · ${source}`}</span>
        <span>{steps.filter(step => step.status === 'completed').length}/{steps.length}</span>
      </div>
      {steps.map((step, index) => (
        <div key={index} className="mt-1 flex gap-2">
          <span className="shrink-0 text-muted">{t(`activity.${step.status}`)}</span>
          <span className="whitespace-pre-wrap break-words">{step.text}</span>
        </div>
      ))}
    </div>
  )
}
