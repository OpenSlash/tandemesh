import { Text, View } from 'react-native'
import type { Task, TaskExecution } from '../lib/api'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { useTheme, type ThemeColors } from '../lib/theme'
import { cn } from '../lib/utils'
import { Badge, type BadgeVariant } from './ui/badge'

type Tone = 'muted' | 'warn' | 'running' | 'ok' | 'err' | 'info'

// Same mapping as web/src/components/status.tsx.
const RUN_TONE: Record<string, Tone> = {
  queued: 'muted',
  leased: 'warn',
  preparing: 'warn',
  running: 'running',
  waiting_approval: 'warn',
  finalizing: 'running',
  succeeded: 'ok',
  failed: 'err',
  cancelled: 'muted',
  pending: 'warn',
  approved: 'ok',
  denied: 'err',
  online: 'ok',
  offline: 'muted',
  draining: 'warn',
}

const TASK_TONE: Record<string, BadgeVariant> = {
  in_progress: 'info',
  done: 'ok',
}

function toneColor(c: ThemeColors, tone: Tone): string {
  switch (tone) {
    case 'running':
      return c.info
    case 'muted':
      return c.muted
    default:
      return c[tone]
  }
}

/** A status value in the user's language, or the raw value for states we do not know. */
export function useStatusLabel(): (status: string) => string {
  const { t } = useI18n()
  return (status) => {
    const key = `status.${status}` as TranslationKey
    const label = t(key)
    return label === key ? status : label
  }
}

/** Run and approval status: a coloured dot and label, like the web's StatusBadge. */
export function StatusBadge({ status }: { status: string }) {
  const { colors } = useTheme()
  const label = useStatusLabel()
  const color = toneColor(colors, RUN_TONE[status] ?? 'muted')
  return (
    <View className="flex-row items-center gap-1.5">
      <View className="rounded-[3px] w-1.5 h-1.5" style={{ backgroundColor: color }} />
      <Text className="text-sm font-medium" style={{ color }}>{label(status)}</Text>
    </View>
  )
}

// Same colours as web/src/components/task-execution.tsx.
const EXECUTION_TONE: Record<TaskExecution['state'], Tone> = {
  needs_you: 'warn',
  running: 'info',
  queued: 'muted',
  failed: 'err',
  to_review: 'ok',
  skipped: 'muted',
}

/** Where agents are with a task, as a dot and label; nothing when they are not on it. */
export function TaskExecutionBadge({ task }: { task: Task }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const state = task.execution?.state
  if (!state) return null
  const handedBack = task.execution?.reason === 'handed_back'
  const color = toneColor(colors, EXECUTION_TONE[state] ?? 'muted')
  return (
    <View className="flex-row items-center gap-1.5">
      <View className="rounded-[3px] w-1.5 h-1.5" style={{ backgroundColor: color }} />
      <Text className="text-sm font-medium" style={{ color }}>{handedBack ? t('attention.handed_back') : t(`execution.${state}` as TranslationKey)}</Text>
    </View>
  )
}

/** Task status as a tinted pill, like the web's TaskStatusBadge; platform states stay grey. */
export function TaskStatusBadge({ status }: { status: string }) {
  const label = useStatusLabel()
  const tone = TASK_TONE[status]
  return (
    <Badge variant={tone ?? (status === 'cancelled' ? 'secondary' : 'outline')} className={status === 'cancelled' ? 'line-through' : undefined}>
      {label(status)}
    </Badge>
  )
}

/** The task status as a dot, for the button that changes it. */
export function TaskStatusDot({ status }: { status: string }) {
  const tone = TASK_TONE[status]
  return <View className={cn('h-1.5 w-1.5 rounded-full', tone === 'info' ? 'bg-info' : tone === 'ok' ? 'bg-ok' : 'bg-muted')} />
}
