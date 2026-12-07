import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  ActivityIndicator,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native'
import { TandemeshClient, type AgentSession, type SessionMessage } from '../lib/api'
import { useRouter } from '../lib/RouterContext'
import { groupSessionMessages } from '../lib/messages'
import { useTheme, type ThemeColors } from '../lib/theme'
import { useSession } from '../lib/SessionContext'
import { AttentionPanel } from '../components/Attention'
import { Button } from '../components/Button'
import { StatusBadge } from '../components/Status'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'

export function SessionDetailScreen() {
  const { t } = useI18n()
  const { params } = useRouter()
  const id = params?.id ?? ''
  const { host, token } = useSession()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])

  const [client] = useState(() => new TandemeshClient(host, token))
  const [session, setSession] = useState<AgentSession | null>(null)
  const [messages, setMessages] = useState<SessionMessage[]>([])
  const [draft, setDraft] = useState('')
  const [sending, setSending] = useState(false)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [expandedThinking, setExpandedThinking] = useState<Record<string, boolean>>({})
  const [runningRunId, setRunningRunId] = useState<string | null>(null)
  const [reload, setReload] = useState(0)
  const scrollRef = useRef<ScrollView>(null)
  const displayMessages = groupSessionMessages(messages)
  const assistantStarted = runningRunId
    ? messages.some((message) => message.runId === runningRunId && message.role === 'assistant')
    : false

  const loadMessages = useCallback(async () => {
    try {
      const result = await client.sessionMessages(id)
      setMessages(result.messages ?? [])
      setError('')
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    }
  }, [client, id, t])

  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        const [detail] = await Promise.all([client.session(id), loadMessages()])
        if (!cancelled) setSession(detail.session)
      } catch (nextError) {
        if (!cancelled) setError(userFacingError(nextError, t))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void load()
    const timer = setInterval(() => void loadMessages(), 4000)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [client, id, loadMessages, t, reload])

  useEffect(() => {
    scrollRef.current?.scrollToEnd({ animated: true })
  }, [messages.length])

  useEffect(() => {
    if (!runningRunId) return
    let cancelled = false
    const tick = async () => {
      try {
        const run = await client.run(runningRunId)
        if (cancelled) return
        await loadMessages()
        if (run.status !== 'running' && run.status !== 'queued' && run.status !== 'leased') {
          setRunningRunId(null)
        }
      } catch {
        // keep polling; transient network failures are expected
      }
    }
    void tick()
    const timer = setInterval(() => void tick(), 1200)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [client, runningRunId, loadMessages])

  const send = async () => {
    const prompt = draft.trim()
    if (!prompt) return
    setSending(true)
    try {
      const run = await client.createSessionRun(id, prompt)
      setDraft('')
      await loadMessages()
      setRunningRunId(run.id)
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setSending(false)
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
    <View style={styles.screen}>
      <View style={styles.header}>
        <Text style={styles.title}>{session?.title || id}</Text>
        <View style={styles.metaRow}>
          <Text style={styles.meta}>{session?.backend || session?.agentId}</Text>
          {session?.lastRunStatus || session?.status ? (
            <StatusBadge status={session?.lastRunStatus || session?.status || ''} />
          ) : null}
        </View>
        {session?.attention ? (
          <AttentionPanel attention={session.attention} sessionId={session.id} onResolved={() => setReload((n) => n + 1)} style={styles.attention} />
        ) : null}
      </View>

      <ScrollView ref={scrollRef} style={styles.messages} contentContainerStyle={styles.messagesContent}>
        {displayMessages.length === 0 ? <Text style={styles.empty}>{t('session.empty')}</Text> : null}
        {displayMessages.map((message) =>
          message.kind === 'reasoning' ? (
            <View key={message.id} style={styles.thinking}>
              <Pressable
                style={styles.thinkingHeader}
                onPress={() =>
                  setExpandedThinking((current) => ({ ...current, [message.id]: !current[message.id] }))
                }
              >
                <Text style={styles.thinkingLabel}>
                  {expandedThinking[message.id] ? t('session.hideThinking') : t('session.showThinking')}
                </Text>
                <Text style={styles.thinkingChevron}>{expandedThinking[message.id] ? '▾' : '▸'}</Text>
              </Pressable>
              {expandedThinking[message.id] ? (
                <Text style={styles.thinkingText}>{message.text}</Text>
              ) : null}
            </View>
          ) : (
            <View
              key={message.id}
              style={[
                styles.message,
                message.role === 'user' ? styles.userMessage : styles.agentMessage,
                message.kind === 'tool' ? styles.toolMessage : null,
              ]}
            >
              <Text style={styles.role}>{message.role || message.kind}</Text>
              <Text style={styles.text}>{message.text}</Text>
            </View>
          ),
        )}
        {runningRunId ? (
          <View style={styles.statusRow}>
            <ActivityIndicator size="small" color={colors.muted} />
            <Text style={styles.statusText}>{assistantStarted ? t('common.responding') : t('common.thinking')}</Text>
          </View>
        ) : null}
        {error ? <Text style={styles.error}>{error}</Text> : null}
      </ScrollView>

      <View style={styles.composer}>
        <TextInput
          value={draft}
          onChangeText={setDraft}
          placeholder={t('session.messagePlaceholder')}
          placeholderTextColor={colors.faint}
          multiline
          style={styles.input}
        />
        <Button
          label={t('common.send')}
          variant="primary"
          loading={sending}
          disabled={!draft.trim() || Boolean(runningRunId)}
          onPress={() => void send()}
        />
      </View>
    </View>
  )
}

const makeStyles = (c: ThemeColors) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: c.bg },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg },
  header: { paddingHorizontal: 16, paddingVertical: 12, borderBottomWidth: 1, borderBottomColor: c.line },
  attention: { marginTop: 10 },
  title: { color: c.fg, fontSize: 16, fontWeight: '600' },
  metaRow: { flexDirection: 'row', alignItems: 'center', gap: 10, marginTop: 3 },
  meta: { color: c.muted, fontSize: 11 },
  messages: { flex: 1 },
  messagesContent: { padding: 14, gap: 8 },
  empty: { color: c.muted, fontSize: 12, textAlign: 'center', marginTop: 20 },
  statusRow: { flexDirection: 'row', alignItems: 'center', gap: 8, paddingVertical: 8 },
  statusText: { color: c.muted, fontSize: 11.5 },
  message: { maxWidth: '92%', borderRadius: 16, paddingHorizontal: 12, paddingVertical: 9 },
  userMessage: { alignSelf: 'flex-end', backgroundColor: c.panel2 },
  agentMessage: { alignSelf: 'stretch', maxWidth: '100%', backgroundColor: 'transparent', borderWidth: 0, borderRadius: 0, paddingHorizontal: 0, paddingVertical: 2 },
  toolMessage: { alignSelf: 'stretch', backgroundColor: c.panel2, borderWidth: 1, borderColor: c.line },
  thinking: { alignSelf: 'stretch', paddingVertical: 2 },
  thinkingHeader: { flexDirection: 'row', alignItems: 'center', gap: 6, paddingVertical: 4 },
  thinkingLabel: { color: c.faint, fontSize: 11.5 },
  thinkingChevron: { color: c.faint, fontSize: 11 },
  thinkingText: { color: c.muted, fontSize: 11.5, lineHeight: 17, paddingVertical: 4 },
  role: { color: c.faint, fontSize: 9.5, textTransform: 'uppercase', letterSpacing: 1, marginBottom: 4 },
  text: { color: c.fgSoft, fontSize: 12.5, lineHeight: 18 },
  error: { color: c.err, fontSize: 11, marginTop: 6 },
  composer: { flexDirection: 'row', alignItems: 'flex-end', gap: 8, padding: 12, borderTopWidth: 1, borderTopColor: c.line },
  input: {
    flex: 1,
    minHeight: 42,
    maxHeight: 120,
    borderRadius: 16,
    borderWidth: 1,
    borderColor: c.line2,
    backgroundColor: c.panel2,
    color: c.fg,
    paddingHorizontal: 12,
    paddingVertical: 9,
    fontSize: 13,
  },
})
