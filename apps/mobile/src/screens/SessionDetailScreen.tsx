import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { ActivityIndicator, Keyboard, KeyboardAvoidingView, Platform, ScrollView, StyleSheet, Text, View } from 'react-native'
import { TandemeshClient, type AgentSession, type SessionMessage } from '../lib/api'
import { useRouter } from '../lib/RouterContext'
import { groupSessionMessages, type DisplayMessage } from '../lib/messages'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
import { useSession } from '../lib/SessionContext'
import { AttentionPanel } from '../components/Attention'
import { StatusDot } from '../components/HostIcons'
import { ChatMessage, ChatWorking, chatListStyle, type ChatItem } from '../components/chat/ChatMessage'
import { ChatComposer } from '../components/chat/ChatComposer'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useAgentName } from '../lib/useAgentName'

// A run in one of these is under way; waiting_approval waits on a person.
const ACTIVE_RUN = new Set(['queued', 'leased', 'preparing', 'running', 'waiting_approval', 'finalizing'])
// Bookkeeping the run records that is not part of the conversation.
const HIDDEN_KINDS = new Set(['result', 'status'])

export function SessionDetailScreen() {
  const { params } = useRouter()
  return <SessionChat sessionId={params?.id ?? ''} />
}

/** A run message as a chat entry, the way a direct conversation shows the same things. */
function toChatItem(message: DisplayMessage): ChatItem | null {
  if (HIDDEN_KINDS.has(message.kind) || !message.text.trim()) return null
  if (message.role === 'user') return { id: message.id, role: 'user', kind: 'text', text: message.text }
  const kind: ChatItem['kind'] =
    message.kind === 'reasoning' ? 'thinking' : message.kind === 'tool' || message.kind === 'plan' || message.kind === 'error' ? message.kind : 'text'
  return { id: message.id, role: 'assistant', kind, text: message.text, outcome: message.outcome }
}

/**
 * A chat with an agent session, which agentd runs over ACP one run per
 * message: its transcript and a composer, laid out as a direct conversation
 * is. An empty sessionId is a chat not started yet; create opens the session
 * on the first message and the parent hears its id through it. bare drops the
 * header, for a page that has its own; bottomGap keeps the composer clear of a
 * floating tab bar, which hides while the keyboard is up.
 */
export function SessionChat({
  sessionId,
  create,
  bare = false,
  bottomGap = 0,
}: {
  sessionId: string
  create?: () => Promise<string>
  bare?: boolean
  bottomGap?: number
}) {
  const { t } = useI18n()
  const agentName = useAgentName()
  const id = sessionId
  const { host, token } = useSession()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])

  const [client] = useState(() => new TandemeshClient(host, token))
  const [session, setSession] = useState<AgentSession | null>(null)
  const [messages, setMessages] = useState<SessionMessage[]>([])
  const [draft, setDraft] = useState('')
  const [sending, setSending] = useState(false)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(Boolean(sessionId))
  // The run sent from here, until the session reports it: it may sit queued first.
  const [pendingRunId, setPendingRunId] = useState<string | null>(null)
  const [reload, setReload] = useState(0)
  const scrollRef = useRef<ScrollView>(null)
  const [keyboard, setKeyboard] = useState(false)
  useEffect(() => {
    if (!bottomGap) return
    const shown = Keyboard.addListener('keyboardDidShow', () => setKeyboard(true))
    const hidden = Keyboard.addListener('keyboardDidHide', () => setKeyboard(false))
    return () => {
      shown.remove()
      hidden.remove()
    }
  }, [bottomGap])

  const items = useMemo(
    () => groupSessionMessages(messages).map(toChatItem).filter((item): item is ChatItem => item !== null),
    [messages],
  )
  const lastRunStatus = session?.lastRunStatus ?? ''
  const waiting = lastRunStatus === 'waiting_approval' || Boolean(session?.attention)
  const working = Boolean(pendingRunId) || ACTIVE_RUN.has(lastRunStatus)

  const refresh = useCallback(
    async (target: string) => {
      try {
        const [detail, result] = await Promise.all([client.session(target), client.sessionMessages(target)])
        setSession(detail.session)
        setMessages(result.messages ?? [])
        setError('')
        return detail.session
      } catch (nextError) {
        setError(userFacingError(nextError, t))
        return null
      } finally {
        setLoading(false)
      }
    },
    [client, t],
  )

  useEffect(() => {
    if (!id) {
      setSession(null)
      setMessages([])
      setLoading(false)
      return
    }
    void refresh(id)
    // Faster while a run is under way, so its reply streams in.
    const timer = setInterval(() => void refresh(id), working ? 1500 : 5000)
    return () => clearInterval(timer)
  }, [id, refresh, reload, working])

  // The session reporting the run sent from here, finished, takes over from the pending mark.
  useEffect(() => {
    if (pendingRunId && session?.lastRunId === pendingRunId && !ACTIVE_RUN.has(lastRunStatus)) setPendingRunId(null)
  }, [pendingRunId, session?.lastRunId, lastRunStatus])

  useEffect(() => {
    scrollRef.current?.scrollToEnd({ animated: true })
  }, [items.length, working])

  const send = async () => {
    const prompt = draft.trim()
    if (!prompt) return
    setSending(true)
    try {
      const target = id || (create ? await create() : '')
      if (!target) return
      const run = await client.createSessionRun(target, prompt)
      setDraft('')
      setPendingRunId(run.id)
      // Not via the effect: a session created just now is not its id yet.
      await refresh(target)
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setSending(false)
    }
  }

  const stop = async () => {
    if (!id) return
    try {
      await client.stopSession(id)
      setPendingRunId(null)
      await refresh(id)
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    }
  }

  if (loading) {
    return (
      <View style={styles.center}>
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }

  return (
    <KeyboardAvoidingView style={styles.screen} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
      {bare ? null : (
        <View style={styles.header}>
          <Text style={styles.title} numberOfLines={1}>{session?.title || id}</Text>
          <View style={styles.subtitleRow}>
            <StatusDot tone={waiting ? 'warn' : working ? 'busy' : 'ok'} />
            <Text style={[styles.subtitle, styles.statusLabel]}>
              {waiting ? t('live.activityWaiting') : working ? t('live.activityWorking') : t('live.activityIdle')}
            </Text>
            <Text style={[styles.subtitle, styles.fill]} numberOfLines={1}>{[agentName(session?.agentId), session?.backend].filter(Boolean).join(' · ')}</Text>
          </View>
        </View>
      )}

      <ScrollView ref={scrollRef} style={styles.fill} contentContainerStyle={chatListStyle}>
        {items.length === 0 && !working ? <Text style={styles.empty}>{t('session.empty')}</Text> : null}
        {items.map((item) => (
          <ChatMessage key={item.id} item={item} />
        ))}
        {working && !waiting ? <ChatWorking label={t('live.working')} /> : null}
        {error ? <Text style={styles.error}>{error}</Text> : null}
      </ScrollView>

      <ChatComposer
        value={draft}
        onChange={setDraft}
        onSend={() => void send()}
        placeholder={t('session.messagePlaceholder')}
        canSend={!working}
        sending={sending}
        onStop={working && id ? () => void stop() : undefined}
        bottomGap={keyboard ? 0 : bottomGap}
        above={
          // Where a direct conversation asks for a permission: right above the box.
          session?.attention ? (
            <AttentionPanel attention={session.attention} sessionId={session.id} onResolved={() => setReload((n) => n + 1)} style={styles.attention} />
          ) : null
        }
      />
    </KeyboardAvoidingView>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    screen: { flex: 1, backgroundColor: c.bg },
    fill: { flex: 1 },
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg },
    header: { paddingHorizontal: 16, paddingVertical: 10, borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: c.line },
    title: { color: c.fg, fontSize: font.lg, fontWeight: '600' },
    subtitleRow: { flexDirection: 'row', alignItems: 'center', gap: 6, marginTop: 3 },
    subtitle: { color: c.muted, fontSize: font.xs },
    statusLabel: { color: c.fgSoft, fontWeight: '600' },
    empty: { color: c.muted, fontSize: font.sm, textAlign: 'center', marginTop: 32 },
    error: { color: c.err, fontSize: font.xs, marginTop: 6 },
    attention: { marginHorizontal: 12, marginBottom: 2 },
  })
