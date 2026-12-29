import { readActivity } from '../../lib/directActivity'
import { readPlan } from '../../lib/messages'
import { memo, useState } from 'react'
import { ActivityIndicator, Pressable, StyleSheet, Text, View } from 'react-native'
import { Check, ChevronDown, ChevronRight, ShieldQuestion, SquareTerminal, X } from 'lucide-react-native'
import { Icon } from '../ui/icon'
import { useI18n } from '../../lib/i18n'
import { useTheme } from '../../lib/theme'
import { splitFailure } from '../../lib/failure'
import { Markdown } from '../Markdown'
import { RunFailure } from '../RunFailure'
import { cn } from '../../lib/utils'

/**
 * One entry of any chat, whatever it came from: a direct conversation's live
 * frames or an agent session's run messages both map to it, so every chat
 * reads the same.
 */
export interface ChatItem {
  id: string | number
  role: 'user' | 'assistant' | 'system' | 'permission'
  kind: 'text' | 'thinking' | 'activity' | 'tool' | 'plan' | 'command' | 'permission' | 'error'
  text: string
  /** On a tool: the status it ended with, once it has. */
  outcome?: string
}

/** Renders a chat entry: the user's bubble, the agent's reply, and what goes on between. */
export const ChatMessage = memo(function ChatMessageView({ item }: { item: ChatItem }) {
  if (item.role === 'user') {
    return (
      <View className="items-end">
        <View className={cn(
            'rounded-2xl px-[13px] py-[9px] max-w-[85%] bg-panel2',
            item.kind === 'command' && 'rounded-lg',
          )}>
          <Text selectable className="text-fg text-base leading-[20px]">{item.text}</Text>
        </View>
      </View>
    )
  }
  if (item.role === 'permission' || item.kind === 'permission') {
    return (
      <View className="flex-row items-center gap-2">
        <Icon as={ShieldQuestion} size={14} className="text-muted" />
        <Text className="shrink text-muted text-sm leading-[17px]">{item.text}</Text>
      </View>
    )
  }
  if (item.kind === 'thinking') return <Thinking text={item.text} />
  if (item.kind === 'activity') return <Activity text={item.text} />
  if (item.kind === 'tool') return <Step title={item.text} status={item.outcome} />
  if (item.kind === 'plan') {
    const steps = readPlan(item.text)
    if (steps) return <PlanCard steps={steps} />
    return (
      <View className="rounded-lg border-hairline border-line px-2.5 py-[7px] bg-transparent">
        <Markdown text={item.text} />
      </View>
    )
  }
  if (item.kind === 'error') {
    return <RunFailure {...splitFailure(item.text)} />
  }
  if (item.role === 'system') return null
  return <Markdown text={item.text} />
})

function Activity({ text }: { text: string }) {
  const activity = readActivity(text)
  if (!activity) return null
  if (activity.kind === 'plan') return <PlanCard steps={activity.steps ?? []} />
  return <Step title={activity.title} status={activity.status} exitCode={activity.exitCode} />
}

/** One thing the agent ran, on a line. Session runs may report other statuses, which say nothing here. */
export function Step({ title, status, exitCode }: { title: string; status?: string; exitCode?: number }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const label = STATUSES.find(known => known === status)
  return (
    <View className="flex-row items-start gap-2">
      <View className="items-center justify-center w-3.5 h-[18px]">
        {status === 'failed' ? <Icon as={X} size={14} className="text-err" />
          : status === 'completed' ? <Icon as={Check} size={14} className="text-ok" />
            : status === 'started' ? <ActivityIndicator color={colors.muted} size="small" className="scale-[0.7]" />
              : <Icon as={SquareTerminal} size={14} className="text-muted" />}
      </View>
      <Text selectable className="shrink text-fg-soft font-mono text-sm leading-[18px]">
        {title}
        {label && <Text className={status === 'failed' ? 'text-err' : 'text-muted'}>  {t(`activity.${label}`)}</Text>}
        {exitCode !== undefined && <Text className="text-muted">  {t('activity.exit')} {exitCode}</Text>}
      </Text>
    </View>
  )
}

const STATUSES = ['pending', 'started', 'completed', 'failed', 'returned', 'unknown'] as const

type PlanStep = NonNullable<Extract<NonNullable<ReturnType<typeof readActivity>>, { kind: 'plan' }>['steps']>[number]

export function FoldTitle({ open, children }: { open: boolean; children: string }) {
  return (
    <View className="flex-row items-center gap-1">
      <Icon as={open ? ChevronDown : ChevronRight} size={14} className="text-muted" />
      <Text className="shrink text-muted text-sm">{children}</Text>
    </View>
  )
}

/** An agent's plan: how far it is, and its steps once opened. */
export function PlanCard({ steps }: { steps: PlanStep[] }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  if (!steps.length) return null
  const done = steps.filter(step => step.status === 'completed').length
  return (
    <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} className="rounded-lg border-hairline border-line px-2.5 py-[7px] bg-panel2" onPress={() => setOpen(value => !value)}>
      <FoldTitle open={open}>{`${t('activity.plan')} · ${done}/${steps.length}`}</FoldTitle>
      {open && steps.map((step, i) => (
        <Text key={i} className="shrink text-fg-soft font-mono text-sm leading-[18px]">{t(`activity.${step.status}`)} · {step.text}</Text>
      ))}
    </Pressable>
  )
}

function Thinking({ text }: { text: string }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  return (
    <View>
      <Pressable onPress={() => setOpen((value) => !value)} hitSlop={6}>
        <FoldTitle open={open}>{t('live.thinkingLabel')}</FoldTitle>
      </Pressable>
      {open ? <Text selectable className="mt-1 text-muted text-sm leading-[18px]">{text}</Text> : null}
    </View>
  )
}

/** The line under the transcript while the agent works. */
export function ChatWorking({ label }: { label: string }) {
  const { colors } = useTheme()
  return (
    <View className="flex-row items-center py-1 gap-2">
      <ActivityIndicator color={colors.muted} size="small" />
      <Text className="shrink text-muted text-xs">{label}</Text>
    </View>
  )
}

/** The list's own spacing, for the ScrollView that holds the entries. */
export const chatListStyle = StyleSheet.create({ content: { paddingHorizontal: 12, paddingVertical: 10, gap: 10 } }).content
