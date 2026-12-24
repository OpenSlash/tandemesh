import '../../lib/webStreams'
import { useCallback, useMemo, useRef, useState, type ReactElement, type ReactNode } from 'react'
import { FlatList, Pressable, StyleSheet, View, type NativeScrollEvent, type NativeSyntheticEvent } from 'react-native'
import { AssistantRuntimeProvider, ThreadPrimitive, useAuiState, useExternalStoreRuntime } from '@assistant-ui/react-native'
import { ArrowDown, ChevronDown, ChevronRight, ShieldQuestion } from 'lucide-react-native'
import { readActivity } from '../../lib/directActivity'
import { useI18n } from '../../lib/i18n'
import { toThreadMessage, toTurns, type LiveMessage, type Turn } from '../../lib/liveTurns'
import { font } from '../../lib/font'
import { tint, useTheme, type ThemeColors } from '../../lib/theme'
import { Button } from '../ui/button'
import { Text } from '../ui/text'
import { MONO } from '../Markdown'
import { ChatMessage, ChatWorking, chatListStyle, type ChatItem } from './ChatMessage'

// From this many tool calls in a row on, they fold into one line.
const FOLD = 3
// Further than this from the end, a button leads back.
const NEAR_END = 80

type Rows = ThreadPrimitive.RowsFlatListProps
const groupTools: Rows['groupBy'] = part => (part.type === 'tool-call' && part.toolName !== 'permission' ? ['group-tool'] : null)

/** A live conversation, shown with assistant-ui. The session's socket and state stay with the caller. */
export function LiveThread({ messages, busy, empty, header, approval, onApproval }: {
  messages: LiveMessage[]
  busy: boolean
  empty: string
  header?: ReactElement
  /** The request that waits for this client's answer. */
  approval?: string
  onApproval: (approved: boolean) => void
}) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const list = useRef<FlatList>(null)
  const [away, setAway] = useState(false)
  const before = useRef<Turn[]>([])
  const turns = useMemo(() => (before.current = toTurns(messages, busy, approval, before.current)), [messages, busy, approval])
  const runtime = useExternalStoreRuntime<Turn>({
    messages: turns,
    isRunning: busy,
    convertMessage: toThreadMessage,
    // The composer below is the session's own: it keeps text until the plane confirms it.
    onNew: async () => {},
    onRespondToToolApproval: answer => onApproval('approved' in answer && answer.approved),
  })
  const onScroll = useCallback(({ nativeEvent: { contentOffset, contentSize, layoutMeasurement } }: NativeSyntheticEvent<NativeScrollEvent>) => {
    setAway(contentSize.height - contentOffset.y - layoutMeasurement.height > NEAR_END)
  }, [])

  return (
    <AssistantRuntimeProvider runtime={runtime}>
      <View style={styles.fill}>
        <ThreadPrimitive.RowsFlatList
          ref={list as never}
          style={styles.fill}
          contentContainerStyle={chatListStyle}
          keyboardShouldPersistTaps="handled"
          groupBy={groupTools}
          onScroll={onScroll}
          ListHeaderComponent={header}
          ListEmptyComponent={<Text style={styles.empty}>{empty}</Text>}
          ListFooterComponent={busy && !approval ? <ChatWorking label={t('live.working')} /> : null}
        >
          {renderRow}
        </ThreadPrimitive.RowsFlatList>
        {away && (
          // A request waits in the thread, so say so while it is out of view.
          <Pressable accessibilityRole="button" style={[styles.jump, approval ? styles.jumpAsk : null]} onPress={() => list.current?.scrollToEnd({ animated: true })}>
            <ArrowDown color={approval ? colors.warn : colors.fg} size={13} />
            <Text style={[styles.jumpText, approval ? styles.jumpTextAsk : null]}>{t(approval ? 'live.permissionRequest' : 'live.jumpToLatest')}</Text>
          </Pressable>
        )}
      </View>
    </AssistantRuntimeProvider>
  )
}

const renderRow: Rows['children'] = info => {
  if (info.type === 'turn-end') return null
  if (info.type === 'message') return <UserMessage />
  const { part, children } = info
  switch (part.type) {
    case 'text':
      return <Entry role="assistant" kind="text" text={part.text} />
    case 'reasoning':
      return <Entry role="assistant" kind="thinking" text={part.text} />
    case 'tool-call':
      if (part.approval) return <Approval text={part.argsText} onAnswer={approved => void part.respondToApproval({ approved })} />
      return <Entry role="assistant" kind={part.toolName as ChatItem['kind']} text={part.argsText} />
    case 'data':
      return <ChatMessage item={part.data as ChatItem} />
    default:
      if ('indices' in part) return <Steps indices={part.indices}>{children}</Steps>
      return <></>
  }
}

function Entry({ role, kind, text }: Omit<ChatItem, 'id'>) {
  const item = useMemo(() => ({ id: '', role, kind, text }), [role, kind, text])
  return <ChatMessage item={item} />
}

function UserMessage() {
  const text = useAuiState(s => s.message.parts.map(part => (part.type === 'text' ? part.text : '')).join(''))
  const kind = useAuiState(s => s.message.metadata.custom?.kind as ChatItem['kind'])
  return <Entry role="user" kind={kind} text={text} />
}

/** Several tool calls in a row: how many, how many failed and the latest, and all of them once opened. */
function Steps({ indices, children }: { indices: readonly number[]; children: ReactNode }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [open, setOpen] = useState(false)
  const parts = useAuiState(s => s.message.parts)
  if (indices.length < FOLD) return <View style={styles.steps}>{children}</View>
  const steps = indices.map(index => {
    const part = parts[index]
    const text = part?.type === 'tool-call' ? part.argsText : ''
    const activity = readActivity(text)
    return activity && activity.kind !== 'plan' ? activity : { title: text, status: '' }
  })
  const failed = steps.filter(step => step.status === 'failed').length
  const Chevron = open ? ChevronDown : ChevronRight
  return (
    <View style={styles.card}>
      <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} style={styles.cardHead} hitSlop={8} onPress={() => setOpen(value => !value)}>
        <Text style={styles.count}>{t('live.steps', { count: steps.length })}</Text>
        {failed > 0 && <Text style={styles.failed}>{t('live.stepsFailed', { count: failed })}</Text>}
        <Text style={styles.latest} numberOfLines={1}>{steps[steps.length - 1].title}</Text>
        <Chevron color={colors.muted} size={14} />
      </Pressable>
      {open && <View style={styles.steps}>{children}</View>}
    </View>
  )
}

function Approval({ text, onAnswer }: { text: string; onAnswer: (approved: boolean) => void }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <View style={[styles.card, styles.ask]}>
      <View style={styles.askHead}>
        <ShieldQuestion color={colors.warn} size={16} />
        <Text selectable style={styles.askText}>{text || t('live.permissionPrompt')}</Text>
      </View>
      <View style={styles.actions}>
        <Button variant="primary" size="sm" onPress={() => onAnswer(true)}><Text>{t('live.approve')}</Text></Button>
        <Button size="sm" onPress={() => onAnswer(false)}><Text>{t('live.deny')}</Text></Button>
      </View>
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    fill: { flex: 1 },
    empty: { color: c.muted, textAlign: 'center', marginTop: 32, fontSize: font.sm },
    card: { borderRadius: 8, borderWidth: 1, borderColor: c.line, paddingHorizontal: 12, paddingVertical: 10, gap: 10 },
    cardHead: { flexDirection: 'row', alignItems: 'center', gap: 8 },
    count: { color: c.muted, fontSize: font.sm, fontWeight: '500' },
    failed: { color: c.err, fontSize: font.sm },
    latest: { flex: 1, color: c.muted, fontSize: font.sm, fontFamily: MONO },
    steps: { gap: 6 },
    ask: { borderColor: tint(c.warn, 0.4), backgroundColor: tint(c.warn, 0.06) },
    askHead: { flexDirection: 'row', alignItems: 'flex-start', gap: 8 },
    askText: { flex: 1, color: c.fg, fontSize: font.base, lineHeight: 19 },
    actions: { flexDirection: 'row', gap: 8 },
    jump: {
      position: 'absolute',
      bottom: 10,
      alignSelf: 'center',
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
      borderRadius: 999,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      paddingHorizontal: 14,
      paddingVertical: 8,
    },
    jumpAsk: { borderColor: c.warn },
    jumpText: { color: c.fg, fontSize: font.sm },
    jumpTextAsk: { color: c.warn },
  })
