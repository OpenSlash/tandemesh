import '../../lib/webStreams'
import { useCallback, useMemo, useRef, useState, type ReactElement, type ReactNode } from 'react'
import { FlatList, Pressable, View, type NativeScrollEvent, type NativeSyntheticEvent } from 'react-native'
import { AssistantRuntimeProvider, ThreadPrimitive, useAuiState, useExternalStoreRuntime } from '@assistant-ui/react-native'
import { ArrowDown, ChevronDown, ChevronRight, ShieldQuestion } from 'lucide-react-native'
import { readActivity } from '../../lib/directActivity'
import { useI18n } from '../../lib/i18n'
import { toThreadMessage, toTurns, type LiveMessage, type Turn } from '../../lib/liveTurns'
import { useTheme } from '../../lib/theme'
import { Button } from '../ui/button'
import { Text } from '../ui/text'
import { ChatMessage, ChatWorking, chatListStyle, type ChatItem } from './ChatMessage'
import { cn } from '../../lib/utils'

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
      <View className="flex-1">
        <ThreadPrimitive.RowsFlatList
          ref={list as never}
          style={{ flex: 1 }}
          contentContainerStyle={chatListStyle}
          keyboardShouldPersistTaps="handled"
          groupBy={groupTools}
          onScroll={onScroll}
          ListHeaderComponent={header}
          ListEmptyComponent={<Text className="mt-8 text-muted text-center text-sm">{empty}</Text>}
          ListFooterComponent={busy && !approval ? <ChatWorking label={t('live.working')} /> : null}
        >
          {renderRow}
        </ThreadPrimitive.RowsFlatList>
        {away && (
          // A request waits in the thread, so say so while it is out of view.
          <Pressable accessibilityRole="button" className={cn(
              'absolute bottom-2.5 self-center flex-row items-center rounded-full border border-line2 px-3.5 py-2 gap-1.5 bg-panel2',
              approval ? 'border-warn' : undefined,
            )} onPress={() => list.current?.scrollToEnd({ animated: true })}>
            <ArrowDown color={approval ? colors.warn : colors.fg} size={13} />
            <Text className={cn('text-fg text-sm', approval ? 'text-warn' : undefined)}>{t(approval ? 'live.permissionRequest' : 'live.jumpToLatest')}</Text>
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
  const [open, setOpen] = useState(false)
  const parts = useAuiState(s => s.message.parts)
  if (indices.length < FOLD) return <View className="gap-1.5">{children}</View>
  const steps = indices.map(index => {
    const part = parts[index]
    const text = part?.type === 'tool-call' ? part.argsText : ''
    const activity = readActivity(text)
    return activity && activity.kind !== 'plan' ? activity : { title: text, status: '' }
  })
  const failed = steps.filter(step => step.status === 'failed').length
  const Chevron = open ? ChevronDown : ChevronRight
  return (
    <View className="rounded-lg border border-line px-3 py-2.5 gap-2.5">
      <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} className="flex-row items-center gap-2" hitSlop={8} onPress={() => setOpen(value => !value)}>
        <Text className="text-muted text-sm font-medium">{t('live.steps', { count: steps.length })}</Text>
        {failed > 0 && <Text className="text-err text-sm">{t('live.stepsFailed', { count: failed })}</Text>}
        <Text className="flex-1 font-mono text-sm text-muted" numberOfLines={1}>{steps[steps.length - 1].title}</Text>
        <Chevron color={colors.muted} size={14} />
      </Pressable>
      {open && <View className="gap-1.5">{children}</View>}
    </View>
  )
}

function Approval({ text, onAnswer }: { text: string; onAnswer: (approved: boolean) => void }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  return (
    <View className="rounded-lg border px-3 py-2.5 gap-2.5 border-warn/40 bg-warn/[0.06]">
      <View className="flex-row items-start gap-2">
        <ShieldQuestion color={colors.warn} size={16} />
        <Text selectable className="flex-1 text-fg text-base leading-[19px]">{text || t('live.permissionPrompt')}</Text>
      </View>
      <View className="flex-row gap-2">
        <Button variant="primary" size="sm" onPress={() => onAnswer(true)}><Text>{t('live.approve')}</Text></Button>
        <Button size="sm" onPress={() => onAnswer(false)}><Text>{t('live.deny')}</Text></Button>
      </View>
    </View>
  )
}
