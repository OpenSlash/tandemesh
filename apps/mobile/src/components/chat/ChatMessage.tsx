import { readActivity } from '../../lib/directActivity'
import { readPlan } from '../../lib/messages'
import { memo, useMemo, useState } from 'react'
import { ActivityIndicator, Pressable, StyleSheet, Text, View } from 'react-native'
import { Check, ShieldQuestion, SquareTerminal, X } from 'lucide-react-native'
import { useI18n } from '../../lib/i18n'
import { font } from '../../lib/font'
import { tint, useTheme, type ThemeColors } from '../../lib/theme'
import { Markdown, MONO } from '../Markdown'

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
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  if (item.role === 'user') {
    return (
      <View style={styles.userRow}>
        <View style={[styles.userBubble, item.kind === 'command' && styles.commandBubble]}>
          <Text selectable style={styles.userText}>{item.text}</Text>
        </View>
      </View>
    )
  }
  if (item.role === 'permission' || item.kind === 'permission') {
    return (
      <View style={styles.notice}>
        <ShieldQuestion color={colors.muted} size={14} />
        <Text style={styles.noticeText}>{item.text}</Text>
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
      <View style={[styles.card, styles.plan]}>
        <Markdown text={item.text} />
      </View>
    )
  }
  if (item.kind === 'error') {
    return (
      <View style={[styles.card, styles.error]}>
        <Text selectable style={styles.errorText}>{item.text}</Text>
      </View>
    )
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
function Step({ title, status, exitCode }: { title: string; status?: string; exitCode?: number }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const label = STATUSES.find(known => known === status)
  return (
    <View style={styles.step}>
      <View style={styles.stepIcon}>
        {status === 'failed' ? <X color={colors.err} size={14} />
          : status === 'completed' ? <Check color={colors.ok} size={14} />
            : status === 'started' ? <ActivityIndicator color={colors.muted} size="small" style={styles.spinner} />
              : <SquareTerminal color={colors.muted} size={14} />}
      </View>
      <Text selectable style={styles.toolText}>
        {title}
        {label && <Text style={status === 'failed' ? styles.failed : styles.stepStatus}>  {t(`activity.${label}`)}</Text>}
        {exitCode !== undefined && <Text style={styles.stepStatus}>  {t('activity.exit')} {exitCode}</Text>}
      </Text>
    </View>
  )
}

const STATUSES = ['pending', 'started', 'completed', 'failed', 'returned', 'unknown'] as const

type PlanStep = NonNullable<Extract<NonNullable<ReturnType<typeof readActivity>>, { kind: 'plan' }>['steps']>[number]

/** An agent's plan: how far it is, and its steps once opened. */
function PlanCard({ steps }: { steps: PlanStep[] }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [open, setOpen] = useState(false)
  if (!steps.length) return null
  const done = steps.filter(step => step.status === 'completed').length
  return (
    <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} style={styles.card} onPress={() => setOpen(value => !value)}>
      <Text style={styles.cardLabel}>{open ? '▾' : '▸'} {t('activity.plan')} · {done}/{steps.length}</Text>
      {open && steps.map((step, i) => (
        <Text key={i} style={styles.toolText}>{t(`activity.${step.status}`)} · {step.text}</Text>
      ))}
    </Pressable>
  )
}

function Thinking({ text }: { text: string }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [open, setOpen] = useState(false)
  return (
    <View>
      <Pressable onPress={() => setOpen((value) => !value)} hitSlop={6}>
        <Text style={styles.thinkingLabel}>{open ? '▾' : '▸'} {t('live.thinkingLabel')}</Text>
      </Pressable>
      {open ? <Text selectable style={styles.thinkingText}>{text}</Text> : null}
    </View>
  )
}

/** The line under the transcript while the agent works. */
export function ChatWorking({ label }: { label: string }) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <View style={styles.working}>
      <ActivityIndicator color={colors.muted} size="small" />
      <Text style={styles.workingText}>{label}</Text>
    </View>
  )
}

/** The list's own spacing, for the ScrollView that holds the entries. */
export const chatListStyle = StyleSheet.create({ content: { paddingHorizontal: 12, paddingVertical: 10, gap: 10 } }).content

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    userRow: { alignItems: 'flex-end' },
    userBubble: { maxWidth: '85%', borderRadius: 16, backgroundColor: c.panel2, paddingHorizontal: 13, paddingVertical: 9 },
    commandBubble: { borderRadius: 8 },
    userText: { color: c.fg, fontSize: font.base, lineHeight: 20 },
    card: {
      borderRadius: 8,
      borderWidth: StyleSheet.hairlineWidth,
      borderColor: c.line,
      backgroundColor: c.panel2,
      paddingHorizontal: 10,
      paddingVertical: 7,
    },
    cardLabel: { color: c.muted, fontSize: font.sm },
    failed: { color: c.err, fontFamily: undefined },
    toolText: { flexShrink: 1, color: c.fgSoft, fontSize: font.sm, lineHeight: 18, fontFamily: MONO },
    step: { flexDirection: 'row', alignItems: 'flex-start', gap: 8 },
    stepIcon: { width: 14, height: 18, alignItems: 'center', justifyContent: 'center' },
    stepStatus: { color: c.muted, fontFamily: undefined },
    spinner: { transform: [{ scale: 0.7 }] },
    plan: { backgroundColor: 'transparent' },
    error: { borderColor: tint(c.err, 0.35), backgroundColor: tint(c.err, 0.1) },
    errorText: { color: c.err, fontSize: font.sm, lineHeight: 17 },
    notice: { flexDirection: 'row', alignItems: 'center', gap: 8 },
    noticeText: { color: c.muted, fontSize: font.sm, lineHeight: 17, flexShrink: 1 },
    thinkingLabel: { color: c.muted, fontSize: font.sm },
    thinkingText: { color: c.muted, fontSize: font.sm, lineHeight: 18, marginTop: 4 },
    working: { flexDirection: 'row', alignItems: 'center', gap: 8, paddingVertical: 4 },
    workingText: { color: c.muted, fontSize: font.xs },
  })
