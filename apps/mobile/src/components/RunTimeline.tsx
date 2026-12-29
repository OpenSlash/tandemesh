import { useState } from 'react'
import { Linking, Pressable, View } from 'react-native'
import type { TimelineRow, TimelineStep } from '../lib/api'
import { failureOf } from '../lib/failure'
import { formatTime, useI18n, type TranslationKey } from '../lib/i18n'
import { FoldTitle, PlanCard, Step } from './chat/ChatMessage'
import { Markdown } from './Markdown'
import { useStatusLabel } from './Status'
import { useSourceName } from './TaskSource'
import { Text } from './ui/text'

type EventRow = Extract<TimelineRow, { kind: 'event' }>

/** What happened in a run, oldest first: the rows the plane drew, as the web shows them. */
export function RunTimeline({ rows, machineName }: { rows: TimelineRow[]; machineName: (id: string) => string }) {
  const { t } = useI18n()
  if (rows.length === 0) return <Text className="text-muted text-sm">{t('run.waitingEvents')}</Text>
  return (
    <View className="rounded-lg border-hairline border-line bg-panel">
      {rows.map((row, i) => (
        <View key={row.seq} className={i ? 'flex-row gap-2.5 px-2.5 py-2 border-t border-hairline border-line' : 'flex-row gap-2.5 px-2.5 py-2'}>
          <Text className="w-11 pt-px text-dim text-xs tabular-nums">{formatTime(row.ts)}</Text>
          <View className="flex-1 min-w-0">
            <RowBody row={row} machineName={machineName} />
          </View>
        </View>
      ))}
    </View>
  )
}

function RowBody({ row, machineName }: { row: TimelineRow; machineName: (id: string) => string }) {
  const { t } = useI18n()
  switch (row.kind) {
    case 'say':
      return <Markdown text={row.text} />
    case 'told':
      return (
        <View className="rounded-md border-hairline border-line px-2.5 py-1.5 bg-panel2">
          <Text selectable className="text-fg text-sm leading-[18px]">{row.text}</Text>
          <Text className={row.state.startsWith('missed') ? 'mt-0.5 text-warn text-xs' : 'mt-0.5 text-muted text-xs'}>
            {t(`run.told.${row.state}` as TranslationKey)}
          </Text>
        </View>
      )
    case 'steps':
      return <Steps steps={row.steps} />
    case 'plan':
      return <PlanCard steps={row.plan} />
    case 'event':
      return <EventLine row={row} machineName={machineName} />
  }
}

/** Tool calls and thoughts between two replies, folded into one line. */
function Steps({ steps }: { steps: TimelineStep[] }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const tools = steps.filter((s) => s.kind === 'tool')
  const failed = tools.filter((s) => s.status === 'failed').length
  const title = [
    tools.length ? t('run.steps', { count: tools.length }) : t('run.thought'),
    failed ? t('run.stepsFailed', { count: failed }) : '',
  ].filter(Boolean).join(' · ')
  return (
    <View>
      <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} hitSlop={6} onPress={() => setOpen((v) => !v)}>
        <FoldTitle open={open}>{title}</FoldTitle>
        {!open && tools[0] ? <Text numberOfLines={1} className="ml-[18px] text-dim font-mono text-xs">{tools[0].text}</Text> : null}
      </Pressable>
      {open ? (
        <View className="mt-1.5 gap-1.5 pl-[18px]">
          {steps.map((s) => (s.kind === 'thought' ? <Thought key={s.seq} text={s.text} /> : <Tool key={s.seq} step={s} />))}
        </View>
      ) : null}
    </View>
  )
}

function Thought({ text }: { text: string }) {
  return <Text selectable className="text-muted text-sm italic leading-[18px]">{text}</Text>
}

/** One tool call; its output shows once tapped. */
function Tool({ step }: { step: TimelineStep }) {
  const [open, setOpen] = useState(false)
  return (
    <View>
      <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} disabled={!step.output} onPress={() => setOpen((v) => !v)}>
        <Step title={step.text} status={step.status} />
      </Pressable>
      {open && step.output ? (
        <Text selectable className="mt-1 rounded-md p-2 bg-panel2 text-fg-soft font-mono text-xs leading-4">{step.output}</Text>
      ) : null}
    </View>
  )
}

function EventLine({ row, machineName }: { row: EventRow; machineName: (id: string) => string }) {
  const { t } = useI18n()
  const sourceName = useSourceName()
  const statusLabel = useStatusLabel()
  const p = row.event.payload ?? {}
  const s = (key: string) => String(p[key] ?? '')
  const provider = sourceName(s('provider'))
  let text: string
  switch (row.event.type) {
    case 'run.leased':
      text = t('run.evLeased', { machine: machineName(s('machine')) })
      break
    case 'workspace.ready':
      text = p.branch ? t('run.evBranch', { branch: s('branch') }) : t('run.evWorkdir', { path: s('path') })
      break
    case 'run.finished':
      text = t('run.evFinished', { status: statusLabel(s('status')) })
      break
    case 'run.retry_scheduled': {
      const reason = failureOf(t, s('code'))?.title
      text = [t('run.retryWaiting', { count: s('retry'), time: s('at') ? formatTime(s('at')) : '' }), reason && t('run.retryReason', { reason })]
        .filter(Boolean)
        .join(' ')
      break
    }
    case 'run.error':
      text = t('run.evError', { message: [s('code'), s('message')].filter(Boolean).join(' ') })
      break
    case 'approval.requested':
      text = t('run.evApproval', { tool: s('tool') })
      break
    case 'doc.written':
      text = t(s('action') === 'append' ? 'run.ev.doc.appended' : 'run.ev.doc.written', { provider })
      break
    case 'doc.write_failed':
      text = `${t('run.ev.doc.write_failed', { provider })} (${s('error')})`
      break
    case 'run.outcome':
      text = t(`run.ev.outcome.${s('outcome') === 'handed_back' ? 'handedBack' : s('outcome') === 'skipped' ? 'skipped' : 'done'}`, { reason: s('reason') })
      break
    case 'writeback.done':
    case 'writeback.failed':
    case 'writeback.skipped': {
      const why = s('error') || s('reason')
      text = t(`run.ev.${row.event.type}`, { provider }) + (why ? ` (${why})` : '')
      break
    }
    default:
      text = t(`run.ev.${row.event.type}` as TranslationKey)
  }
  const url = row.event.type === 'doc.written' && /^https?:\/\//.test(s('url')) ? s('url') : ''
  return (
    <Text selectable className={row.event.bad ? 'text-err text-sm' : 'text-muted text-sm'}>
      {text}
      {url ? (
        <Text className="text-fg underline" onPress={() => void Linking.openURL(url)}>
          {' '}
          {s('title') || url}
        </Text>
      ) : null}
    </Text>
  )
}
