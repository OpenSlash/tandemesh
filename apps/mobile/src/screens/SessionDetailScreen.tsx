import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { ActivityIndicator, Keyboard, ScrollView, Text, View } from 'react-native'
import { TandemeshApiError, TandemeshClient, type AgentSession, type SessionMessage } from '../lib/api'
import { useRouter } from '../lib/RouterContext'
import { groupSessionMessages, type DisplayMessage } from '../lib/messages'
import { useTheme } from '../lib/theme'
import { useConnectivity, useSession } from '../lib/SessionContext'
import { AttentionPanel } from '../components/Attention'
import { DevPreview } from '../components/DevPreview'
import { withPickedNote } from '../lib/devPreview'
import { KeyboardSpace } from '../components/KeyboardSpace'
import { PageMenu } from '../components/PageHeaderActions'
import { usePageHeader } from '../lib/PageHeader'
import { ChatMessage, ChatWorking, chatListStyle, type ChatItem } from '../components/chat/ChatMessage'
import { ChatComposer, ComposerChip } from '../components/chat/ChatComposer'
import { Dialog } from '../components/ui/dialog'
import { Option } from '../components/ui/option'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useAgentName } from '../lib/useAgentName'
import { withChosen } from '../lib/models'
import { useAgentModels } from '../lib/useAgentModels'
import { waitText } from '../lib/wait'

// A run in one of these is under way; waiting_approval waits on a person.
const ACTIVE_RUN = new Set(['queued', 'leased', 'preparing', 'running', 'waiting_approval', 'finalizing'])
// In one of these the run has an agent at work that can be told something.
const TAKES_MESSAGES = new Set(['leased', 'preparing', 'running', 'waiting_approval'])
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
 * on the first message and the parent hears its id through it. bottomGap keeps the composer clear of a
 * floating tab bar, which hides while the keyboard is up.
 */
export function SessionChat({
  sessionId,
  create,
  agentId,
  bottomGap = 0,
}: {
  sessionId: string
  create?: (model?: string) => Promise<string>
  /** The agent of a chat not started yet. */
  agentId?: string
  bottomGap?: number
}) {
  const { t } = useI18n()
  const agentName = useAgentName()
  const { navigate } = useRouter()
  const id = sessionId
  const { host, token } = useSession()
  const { colors } = useTheme()
  const { offline } = useConnectivity()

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
  // The model picked before the chat starts; afterwards the session has it.
  const [chosen, setChosen] = useState('')
  const [picking, setPicking] = useState(false)
  const [previewing, setPreviewing] = useState(false)
  const { agent, models, fallback } = useAgentModels(client, session?.agentId ?? agentId, session?.backend)
  const model = (id ? session?.model : chosen) || agent?.model || fallback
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
  const telling = TAKES_MESSAGES.has(lastRunStatus)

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
    let cancelled = false
    Promise.all([client.saved.session(id), client.saved.sessionMessages(id)])
      .then(([detail, kept]) => {
        if (cancelled) return
        setSession((current) => (current?.id === id ? current : detail.session))
        setMessages((current) => (current.length ? current : kept.messages ?? []))
        setLoading(false)
      })
      .catch(() => {
        // Nothing kept: the plane's answer comes first.
      })
    void refresh(id)
    // Faster while a run is under way, so its reply streams in.
    const timer = setInterval(() => void refresh(id), working ? 1500 : 5000)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [client, id, refresh, reload, working])

  // The session reporting the run sent from here, finished, takes over from the pending mark.
  useEffect(() => {
    if (pendingRunId && session?.lastRunId === pendingRunId && !ACTIVE_RUN.has(lastRunStatus)) setPendingRunId(null)
  }, [pendingRunId, session?.lastRunId, lastRunStatus])

  useEffect(() => {
    scrollRef.current?.scrollToEnd({ animated: true })
  }, [items.length, working])

  // False when the run ended meanwhile, so the message is the next turn.
  const tell = async (runId: string, text: string) => {
    try {
      await client.messageRun(runId, text)
      return true
    } catch (nextError) {
      if (nextError instanceof TandemeshApiError && nextError.status === 409) return false
      throw nextError
    }
  }

  const send = async () => {
    const prompt = draft.trim()
    if (!prompt) return
    setSending(true)
    try {
      const target = id || (create ? await create(chosen || undefined) : '')
      if (!target) return
      const told = telling && session?.lastRunId ? await tell(session.lastRunId, prompt) : false
      if (!told) setPendingRunId((await client.createSessionRun(target, prompt)).id)
      // An element picked in the preview meanwhile stays.
      setDraft((current) => (current.trimStart().startsWith(prompt) ? current.trimStart().slice(prompt.length).trimStart() : current))
      // Not via the effect: a session created just now is not its id yet.
      await refresh(target)
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setSending(false)
    }
  }

  const pickModel = async (next: string) => {
    setPicking(false)
    if (next === model) return
    if (!id) {
      setChosen(next)
      return
    }
    try {
      const updated = await client.setSessionModel(id, next)
      setSession((current) => (current ? { ...current, model: updated.model } : current))
    } catch (nextError) {
      setError(userFacingError(nextError, t))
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

  const runId = session?.lastRunId
  // Nothing takes it on a page with a top of its own.
  const { header, menuOpen, closeMenu } = usePageHeader({
    title: session?.title || t('session.title'),
    status: session ? {
      tone: waiting ? 'warn' : working ? 'busy' : 'ok',
      text: [t(waiting ? 'live.activityWaiting' : working ? 'live.activityWorking' : 'live.activityIdle'), agentName(session.agentId), session.backend]
        .filter(Boolean).join(' · '),
    } : undefined,
    menuLabel: t('terminal.more'),
    // Both need the folder of a run.
    menu: runId ? [
      { key: 'preview', label: t('preview.title'), symbol: 'globe', icon: 'preview' },
      { key: 'changes', label: t('directGit.title'), symbol: 'arrow.triangle.branch', icon: 'changes' },
    ] : [],
  }, {
    pick: (key) => {
      if (key === 'preview') setPreviewing(true)
      else if (runId) navigate('Diff', { id: runId })
    },
    menu: Keyboard.dismiss,
  })

  if (loading) {
    return (
      <View className="flex-1 items-center justify-center bg-bg">
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }

  return (
    <KeyboardSpace className="flex-1 bg-bg">
      <ScrollView ref={scrollRef} className="flex-1" contentContainerStyle={chatListStyle}>
        {items.length === 0 && !working ? <Text className="mt-8 text-muted text-sm text-center">{t('session.empty')}</Text> : null}
        {items.map((item) => (
          <ChatMessage key={item.id} item={item} />
        ))}
        {working && !waiting ? (
          <ChatWorking label={lastRunStatus === 'queued' && session?.waitingFor ? waitText(t, session.waitingFor) : t('live.working')} />
        ) : null}
        {!working && session?.waitingFor ? <Text className="text-warn text-xs text-center">{waitText(t, session.waitingFor)}</Text> : null}
        {error && !offline ? <Text className="mt-1.5 text-err text-xs">{error}</Text> : null}
      </ScrollView>

      <ChatComposer
        value={draft}
        onChange={setDraft}
        onSend={() => void send()}
        placeholder={t(telling ? 'session.tellPlaceholder' : 'session.messagePlaceholder')}
        canSend={!working || telling}
        sending={sending}
        onStop={working && id ? () => void stop() : undefined}
        bottomGap={keyboard ? 0 : bottomGap}
        toolbar={
          <>
            {models.length > 0 ? (
              <ComposerChip
                label={models.find((item) => item.id === model)?.name || model || t('live.defaultModel')}
                onPress={() => setPicking(true)}
                accessibilityLabel={t('live.model')}
              />
            ) : null}
          </>
        }
        above={
          // Where a direct conversation asks for a permission: right above the box.
          session?.attention ? (
            <AttentionPanel attention={session.attention} sessionId={session.id} onResolved={() => setReload((n) => n + 1)} className="mx-3 mb-0.5" />
          ) : null
        }
      />
      {menuOpen ? <PageMenu header={header} onClose={closeMenu} /> : null}
      {previewing && id ? <DevPreview source="sessions" id={id} onClose={() => setPreviewing(false)}
        onPick={(wish, port, element) => { setDraft((current) => withPickedNote(current, wish, port, element)); return true }} /> : null}
      {picking ? (
        <Dialog title={t('live.model')} placement="bottom" flush onClose={() => setPicking(false)}>
          {withChosen(models, model).map((item) => (
            <Option key={item.id} label={item.name || item.id} selected={item.id === model} onPress={() => void pickModel(item.id)} />
          ))}
        </Dialog>
      ) : null}
    </KeyboardSpace>
  )
}
