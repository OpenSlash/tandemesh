import { readActivity } from '../../lib/directActivity'
import { readPlan } from '../../lib/messages'
import { memo, useMemo, useState } from 'react'
import { ActivityIndicator, Pressable, StyleSheet, Text, View } from 'react-native'
import { Bot, ShieldQuestion } from 'lucide-react-native'
import { useI18n } from '../../lib/i18n'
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

// The width of the avatar and its gap: entries that belong to the agent's
// reply line up under its text.
const INDENT = 32

/** Renders a chat entry: the user's bubble, the agent's reply with its avatar, and what goes on between. */
export const ChatMessage = memo(function ChatMessageView({ item }: { item: ChatItem }) {
  const { t } = useI18n()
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
        <ShieldQuestion color={colors.warn} size={14} />
        <Text style={styles.noticeText}>{item.text}</Text>
      </View>
    )
  }
  if (item.kind === 'thinking') return <Thinking text={item.text} />
  if (item.kind === 'activity') return <Activity text={item.text} />
  if (item.kind === 'tool') {
    return (
      <View style={styles.card}>
        <Text style={styles.cardLabel}>
          {t('live.toolLabel')}
          {item.outcome === 'completed' && ` · ${t('activity.completed')}`}
          {item.outcome === 'failed' && <Text style={styles.failed}> · {t('activity.failed')}</Text>}
        </Text>
        <Text selectable style={styles.toolText}>{item.text}</Text>
      </View>
    )
  }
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
  return (
    <View style={styles.agentRow}>
      <View style={styles.avatar}>
        <Bot color={colors.muted} size={13} />
      </View>
      <View style={styles.agentBody}>
        <Markdown text={item.text} />
      </View>
    </View>
  )
})

function Activity({ text }: { text: string }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const activity = readActivity(text)
  if (!activity) return null
  const source = activity.source === 'acp' ? 'ACP' : activity.source === 'codex' ? 'Codex' : 'Native'
  const label = `${t(`activity.${activity.kind}`)} · ${source}`
  if (activity.kind === 'plan') return <PlanCard steps={activity.steps ?? []} source={source} />
  return (
    <View style={styles.card}>
      <Text style={styles.cardLabel}>{label}</Text>
      <Text selectable style={activity.status === 'failed' ? styles.errorText : styles.toolText}>
        {activity.title} · {t(`activity.${activity.status}`)}
        {activity.exitCode !== undefined && ` · ${t('activity.exit')} ${activity.exitCode}`}
      </Text>
    </View>
  )
}

type Step = NonNullable<Extract<NonNullable<ReturnType<typeof readActivity>>, { kind: 'plan' }>['steps']>[number]

/** An agent's plan: how far it is, and its steps once opened. */
function PlanCard({ steps, source }: { steps: Step[]; source?: string }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [open, setOpen] = useState(false)
  if (!steps.length) return null
  const done = steps.filter(step => step.status === 'completed').length
  return (
    <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} style={styles.card} onPress={() => setOpen(value => !value)}>
      <Text style={styles.cardLabel}>{open ? '▾' : '▸'} {t('activity.plan')}{source ? ` · ${source}` : ''} · {done}/{steps.length}</Text>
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
    <View style={styles.indented}>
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
    userText: { color: c.fg, fontSize: 14, lineHeight: 20 },
    agentRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 8 },
    avatar: {
      width: 24,
      height: 24,
      borderRadius: 12,
      borderWidth: 1,
      borderColor: c.line,
      alignItems: 'center',
      justifyContent: 'center',
      marginTop: 1,
    },
    agentBody: { flex: 1, minWidth: 0 },
    indented: { marginLeft: INDENT },
    card: {
      marginLeft: INDENT,
      borderRadius: 8,
      borderWidth: StyleSheet.hairlineWidth,
      borderColor: c.line,
      backgroundColor: c.panel2,
      paddingHorizontal: 10,
      paddingVertical: 7,
    },
    cardLabel: { color: c.muted, fontSize: 9, textTransform: 'uppercase', letterSpacing: 1, marginBottom: 3 },
    failed: { color: c.err },
    toolText: { color: c.muted, fontSize: 11, fontFamily: MONO },
    plan: { backgroundColor: 'transparent' },
    error: { borderColor: tint(c.err, 0.35), backgroundColor: tint(c.err, 0.1) },
    errorText: { color: c.err, fontSize: 12, lineHeight: 17 },
    notice: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
      alignSelf: 'center',
      maxWidth: '92%',
      borderRadius: 8,
      borderWidth: 1,
      borderColor: tint(c.warn, 0.35),
      backgroundColor: tint(c.warn, 0.1),
      paddingHorizontal: 10,
      paddingVertical: 7,
    },
    noticeText: { color: c.fg, fontSize: 12, lineHeight: 17, flexShrink: 1 },
    thinkingLabel: { color: c.muted, fontSize: 11.5 },
    thinkingText: { color: c.muted, fontSize: 11.5, lineHeight: 17, fontStyle: 'italic', marginTop: 4 },
    working: { flexDirection: 'row', alignItems: 'center', gap: 8, marginLeft: INDENT, paddingVertical: 4 },
    workingText: { color: c.muted, fontSize: 11.5 },
  })
