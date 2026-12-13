import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import {
  Alert,
  Keyboard,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  View,
} from 'react-native'
import { Modal } from './Modal'
import { Check, Info, List, ShieldQuestion, X } from 'lucide-react-native'
import { useTheme, tint, type ThemeColors } from '../lib/theme'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { useAgentName } from '../lib/useAgentName'
import { isNetworkError, userFacingError } from '../lib/errors'
import { removePreference } from '../lib/preferences'
import { routed } from '../lib/tailnet'
import { useSession } from '../lib/SessionContext'
import { TandemeshClient, type Conversation, type FileEntry, type NativeProcess, type TranscriptMessage } from '../lib/api'
import { Button } from './Button'
import { useTopInset } from './Screen'
import { ChatMessage, ChatWorking, chatListStyle, type ChatItem } from './chat/ChatMessage'
import { ChatComposer, ComposerChip } from './chat/ChatComposer'
import { StatusDot } from './HostIcons'
import { DIALOG_WIDTH } from '../lib/layout'

type Role = 'user' | 'assistant' | 'system' | 'permission'
type Kind = 'text' | 'thinking' | 'tool' | 'plan' | 'command' | 'permission' | 'error' | 'turn-start' | 'turn-end'

type Message = {
  id: number
  role: Role
  kind: Kind
  text: string
  requestId?: string
}

type WireMessage = {
  type: string
  sid?: string
  payload?: Record<string, unknown>
}

function payloadText(payload: Record<string, unknown> | undefined): string {
  if (!payload) return ''
  if (typeof payload.data === 'string') {
    const raw = payload.data
    try {
      const event = JSON.parse(raw) as Record<string, any>
      if (event.type === 'user' && event.message?.content) return String(event.message.content)
      if (event.type === 'assistant' && Array.isArray(event.message?.content)) {
        return event.message.content.map((part: any) => String(part?.text ?? '')).join('')
      }
      if (event.type === 'content_block_delta' && event.delta?.text) return String(event.delta.text)
      if (event.type === 'system' && event.content) return String(event.content)
      return ''
    } catch {
      return raw
    }
  }
  if (typeof payload.text === 'string') return payload.text
  return ''
}

function textOf(value: any): string {
  if (typeof value === 'string') return value
  if (Array.isArray(value)) return value.map((part) => textOf(part)).join('')
  if (value && typeof value === 'object') {
    if (typeof value.text === 'string') return value.text
    if (typeof value.content === 'string') return value.content
  }
  return ''
}

function decodeTextPayload(payload: Record<string, unknown> | undefined): { role: Role; kind: Kind; text: string } | null {
  if (!payload) return null
  if (typeof payload.data !== 'string') {
    const text = payloadText(payload)
    return text ? { role: 'assistant', kind: 'text', text } : null
  }
  const raw = payload.data
  const thinking = Boolean(payload.thinking)
  try {
    const event = JSON.parse(raw) as Record<string, any>
    if (event.type === 'user') {
      // The local client renders the optimistic user bubble already.
      return null
    }
    if (event.type === 'assistant') {
      const text = textOf(event.message?.content)
      return { role: 'assistant', kind: 'text', text }
    }
    if (event.type === 'content_block_delta') {
      return { role: 'assistant', kind: 'text', text: String(event.delta?.text ?? '') }
    }
    if (
      event.type === 'content_block_start' ||
      event.type === 'content_block_stop' ||
      event.type === 'message_start' ||
      event.type === 'message_stop' ||
      event.type === 'message_delta'
    ) {
      return null
    }
    if (event.type === 'system') {
      const text = textOf(event.content ?? event.message?.content)
      return text ? { role: 'system', kind: 'text', text } : null
    }
    if (event.type === 'reasoning' || event.type === 'thinking') {
      const text = textOf(event.delta?.text ?? event.content ?? event.text)
      return text ? { role: 'assistant', kind: 'thinking', text } : null
    }
    return null
  } catch {
    if (raw.trimStart().startsWith('[tool] ')) {
      return { role: 'assistant', kind: 'tool', text: raw.trimStart().slice(7) }
    }
    if (raw.trimStart().startsWith('{') || raw.includes('[object Object]')) return null
    return { role: 'assistant', kind: thinking ? 'thinking' : 'text', text: raw }
  }
}

interface RuntimeModel {
  id: string
  title?: string
}

/** The models a keepalive's runtime catalog lists, first entry with any. */
function modelsFrom(catalog: unknown): RuntimeModel[] {
  if (!Array.isArray(catalog)) return []
  for (const entry of catalog as { models?: unknown }[]) {
    if (!Array.isArray(entry?.models)) continue
    const models = (entry.models as { id?: unknown; title?: unknown }[])
      .filter((item) => typeof item?.id === 'string' && item.id)
      .map((item) => ({ id: String(item.id), title: typeof item.title === 'string' ? item.title : undefined }))
    if (models.length > 0) return models
  }
  return []
}

// The modes each native runtime takes (agent-bridge normalizes anything else away).
const PERMISSION_MODES: Record<string, string[]> = {
  codex: ['default', 'dontAsk', 'bypassPermissions'],
  claude: ['default', 'acceptEdits', 'plan', 'bypassPermissions'],
}
const SANDBOX_MODES = ['read-only', 'workspace-write', 'danger-full-access']

export function LiveSessionPanel({
  visible,
  onClose,
  hostId,
  conversationId,
  conversation,
  onOpenSessions,
  children,
}: {
  visible: boolean
  onClose: () => void
  hostId?: string
  conversationId?: string
  conversation?: Conversation
  onOpenSessions?: () => void
  // Sheets the caller opens over the panel. iOS presents a Modal only over the one it is
  // nested in, so a sibling of this full-screen Modal would never appear.
  children?: ReactNode
}) {
  const { t } = useI18n()
  const agentName = useAgentName()
  const { colors } = useTheme()
  const { host, token: planeToken } = useSession()
  const styles = useMemo(() => makeStyles(colors), [colors])
  // A full-screen Modal starts under the status bar; the header clears it.
  const top = useTopInset()
  const [activeHostId, setActiveHostId] = useState(hostId ?? '')
  const [resuming, setResuming] = useState(false)
  const [connected, setConnected] = useState(false)
  const [controller, setController] = useState(true)
  const [leaseOwner, setLeaseOwner] = useState('')
  const [typingOwner, setTypingOwner] = useState('')
  const [readonlyMessages, setReadonlyMessages] = useState<TranscriptMessage[]>([])
  const [nativeOwner, setNativeOwner] = useState('')
  const [nativeOpen, setNativeOpen] = useState(false)
  const [nativeProcesses, setNativeProcesses] = useState<NativeProcess[]>([])
  const [nativeLoading, setNativeLoading] = useState(false)
  const [input, setInput] = useState('')
  const [messages, setMessages] = useState<Message[]>([])
  const [permission, setPermission] = useState<Message | null>(null)
  const [working, setWorking] = useState(false)
  const [queue, setQueue] = useState<string[]>([])
  const [detailOpen, setDetailOpen] = useState(false)
  const [picker, setPicker] = useState<'model' | 'permission' | 'sandbox' | null>(null)
  const [commandOpen, setCommandOpen] = useState(false)
  const [fileOpen, setFileOpen] = useState(false)
  const [currentModel, setCurrentModel] = useState('')
  // Empty until the session reports them: a session that never does (ACP) cannot
  // switch them, so their chips stay hidden.
  const [permissionMode, setPermissionMode] = useState('')
  const [sandboxMode, setSandboxMode] = useState('')
  const [runtimeModels, setRuntimeModels] = useState<RuntimeModel[]>([])
  const [files, setFiles] = useState<FileEntry[]>([])
  const socket = useRef<WebSocket | null>(null)
  const nextID = useRef(1)
  const scroll = useRef<ScrollView>(null)

  useEffect(() => {
    // Remove legacy manual connection secrets from older builds.
    void removePreference('live.url')
    void removePreference('live.token')
    return () => {
      socket.current?.close()
      socket.current = null
    }
  }, [])

  const lastError = useRef('')
  const notifyError = (message: string) => {
    const text = message.trim()
    if (!text || lastError.current === text) return
    lastError.current = text
    Alert.alert(t('live.errorTitle'), text, [{ text: t('common.ok'), onPress: () => { lastError.current = '' } }])
  }

  const notifyNetworkError = (retry: () => void) => {
    Alert.alert(t('live.errorTitle'), t('common.networkError'), [
      { text: t('common.ok'), style: 'cancel' },
      { text: t('common.retry'), onPress: retry },
    ])
  }

  const notifyRetryError = (message: string, retry: () => void) => {
    Alert.alert(t('live.errorTitle'), message, [
      { text: t('common.ok'), style: 'cancel' },
      { text: t('common.retry'), onPress: retry },
    ])
  }

  const append = (role: Role, text: string, kind: Kind = 'text', requestId?: string) => {
    if (!text) return
    setMessages((prev) => {
      const last = prev[prev.length - 1]
      if (
        last &&
        role === 'assistant' &&
        (kind === 'text' || kind === 'thinking') &&
        last.role === 'assistant' &&
        last.kind === kind
      ) {
        return [...prev.slice(0, -1), { ...last, text: last.text + text }]
      }
      return [...prev, { id: nextID.current++, role, kind, text, requestId }]
    })
  }

  const connect = async (reset = true, targetURL = '', targetToken = '') => {
    socket.current?.close()
    if (reset) setMessages([])
    setPermission(null)
    setController(true)
    const effectiveURL = targetURL.trim()
    const effectiveToken = targetToken.trim()
    let target = effectiveURL
    if (effectiveToken) target += (target.includes('?') ? '&' : '?') + 'token=' + encodeURIComponent(effectiveToken)
    try {
      const next = new WebSocket(routed(target))
      socket.current = next
      next.onopen = () => {
        setConnected(true)
      }
      next.onerror = () => {
        notifyError(t('live.connectionFailed'))
      }
      next.onclose = () => {
        setConnected(false)
      }
      next.onmessage = (event) => {
        let msg: WireMessage
        try {
          msg = JSON.parse(String(event.data)) as WireMessage
        } catch {
          return
        }
        if (msg.type === 'text') {
          const decoded = decodeTextPayload(msg.payload)
          if (decoded?.text) append(decoded.role, decoded.text, decoded.kind)
          return
        }
        if (msg.type === 'turn-start') {
          setWorking(true)
          append('system', 'turn', 'turn-start')
          return
        }
        if (msg.type === 'permission-request') {
          const requestID = String(msg.payload?.request_id ?? '')
          const summary = String(msg.payload?.summary ?? msg.payload?.tool ?? t('live.permissionRequest'))
          const item: Message = { id: nextID.current++, role: 'permission', kind: 'permission', text: summary, requestId: requestID }
          setMessages((prev) => [...prev, item])
          setPermission(item)
          return
        }
        if (msg.type === 'keepalive') {
          const payload = msg.payload as Record<string, any> | undefined
          if (payload?.model) setCurrentModel(String(payload.model))
          if (payload?.permission_mode) setPermissionMode(String(payload.permission_mode))
          if (payload?.sandbox_mode) setSandboxMode(String(payload.sandbox_mode))
          const models = modelsFrom(payload?.runtime_catalog)
          if (models.length > 0) setRuntimeModels(models)
          return
        }
        if (msg.type === 'control') {
          const payload = msg.payload as { action?: string; controller?: boolean; owner?: string; kind?: string } | undefined
          if (payload?.action === 'lease') {
            setController(Boolean(payload.controller))
            setLeaseOwner(String(payload.owner ?? ''))
          }
          if (payload?.action === 'activity' && payload.kind === 'typing') {
            setTypingOwner(String(payload.owner ?? ''))
          }
        }
        if (msg.type === 'turn-end') {
          setPermission(null)
          setWorking(false)
        }
        if (msg.type === 'error') append('system', String(msg.payload?.message ?? t('live.unknownError')), 'error')
      }
    } catch (nextError) {
      notifyError(nextError instanceof Error ? nextError.message : String(nextError))
    }
  }

  useEffect(() => {
    if (hostId) setActiveHostId(hostId)
  }, [hostId])

  const resumeConnection = async (attempt = 0) => {
    if (!conversationId) return
    setResuming(true)
    try {
      const resumed = await new TandemeshClient(host, planeToken).resumeConversation(conversationId)
      if (resumed.hostId) setActiveHostId(resumed.hostId)
    } catch (nextError) {
      if (isNetworkError(nextError)) {
        notifyNetworkError(() => void resumeConnection())
        return
      }
      const message = userFacingError(nextError, t)
      // DSH/ACP startup can lose a race with a stale provider process. Retry
      // once automatically before surfacing the error.
      const transient = /live host did not connect|ACP initialize|timed out/i.test(message)
      if (transient && attempt === 0) {
        setTimeout(() => void resumeConnection(1), 1500)
        return
      }
      if (transient) {
        notifyRetryError(message, () => void resumeConnection(1))
        return
      }
      notifyError(/in use by another Codex client/i.test(message) ? t('live.sessionLocked') : message)
    } finally {
      setResuming(false)
    }
  }

  useEffect(() => {
    if (!visible || !activeHostId) return
    const base = host.startsWith('https://')
      ? host.replace('https://', 'wss://')
      : host.startsWith('http://')
        ? host.replace('http://', 'ws://')
        : host
    const target = `${base.replace(/\/$/, '')}/api/v1/live/hosts/${encodeURIComponent(activeHostId)}/ws?client=mobile`
    const timer = setTimeout(() => void connect(false, target, planeToken), 150)
    if (conversationId) {
      new TandemeshClient(host, planeToken)
        .conversation(conversationId)
        .then((result) => {
          setMessages(
            result.messages
              .filter(
                (message) =>
                  !message.text.includes('[object Object]') &&
                  (message.kind === 'permission' ||
                    message.kind === 'error' ||
                    message.kind === 'turn-start' ||
                    message.kind === 'turn-end' ||
                    message.role !== 'system'),
              )
              .map((message) => ({
                id: nextID.current++,
                role: message.role === 'user' ? 'user' : message.role === 'system' ? 'system' : 'assistant',
                kind: message.kind as Kind,
                text: message.text,
              })),
          )
        })
        .catch(() => undefined)
    }
    return () => clearTimeout(timer)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [visible, activeHostId, conversationId, host, planeToken])

  // Sends only what changed: the session restarts for a new model or mode, and an ACP
  // session refuses modes altogether. The keepalive that follows confirms the change.
  const sendConfig = (patch: { model?: string; permissionMode?: string; sandboxMode?: string }) => {
    if (socket.current?.readyState !== WebSocket.OPEN) return
    const payload: Record<string, unknown> = {}
    if (patch.model !== undefined) Object.assign(payload, { model: patch.model, apply_model: true })
    if (patch.permissionMode !== undefined) payload.permission_mode = patch.permissionMode
    if (patch.sandboxMode !== undefined) payload.sandbox_mode = patch.sandboxMode
    socket.current.send(JSON.stringify({ type: 'session-config', payload }))
  }

  const runtime = conversation?.runtimeId ?? ''
  const modelLabel = (id: string) => runtimeModels.find((item) => item.id === id)?.title || id || t('live.defaultModel')
  const modeLabel = (kind: 'permission' | 'sandbox', value: string) => {
    const key = `live.${kind}.${value}` as TranslationKey
    const label = t(key)
    return label === key ? value : label
  }
  // The choices offered: models as the session lists them, with the current one even if
  // the list leaves it out; modes as the runtime takes them.
  const choices = (kind: 'model' | 'permission' | 'sandbox'): string[] => {
    if (kind === 'model') {
      const ids = runtimeModels.map((item) => item.id)
      return currentModel && !ids.includes(currentModel) ? [currentModel, ...ids] : ids
    }
    if (kind === 'permission') return PERMISSION_MODES[runtime] ?? (permissionMode ? [permissionMode] : [])
    return SANDBOX_MODES
  }

  const updateInput = (value: string) => {
    setInput(value)
    const commandMode = /[/\\／＼⁄∕]/.test(value) && !value.includes(' ')
    if (commandMode) Keyboard.dismiss()
    setCommandOpen(commandMode)
    const match = value.match(/[@＠]([^\s@]*)$/)
    if (match && conversation?.cwd) {
      const query = match[1]
      Keyboard.dismiss()
      setFileOpen(true)
      new TandemeshClient(host, planeToken)
        .files(conversation.cwd, query)
        .then((result) => {
          setFiles(result.items)
          setFileOpen(true)
        })
        .catch(() => {
          setFiles([])
          setFileOpen(true)
        })
    } else {
      setFileOpen(false)
      setFiles([])
    }
  }

  const applyFile = (file: FileEntry) => {
    const at = input.lastIndexOf('@')
    setInput(`${input.slice(0, at)}@${file.rel} `)
    setFiles([])
  }

  const commands = ['/clear', '/compact', '/model', '/permissions', '/help']
  const applyCommand = (command: string) => {
    setInput(`${command} `)
  }

  const send = () => {
    const text = input.trim()
    if (!text) return
    if (socket.current?.readyState !== WebSocket.OPEN) {
      Alert.alert(t('live.disconnected'), t('live.reconnectHint'), [
        { text: t('common.cancel'), style: 'cancel' },
        { text: t('live.reconnect'), onPress: () => void resumeConnection() },
      ])
      return
    }
    if (working) {
      setQueue((current) => [...current, text])
      setInput('')
      return
    }
    if (!controller) {
      socket.current.send(JSON.stringify({ type: 'control', payload: { action: 'takeover' } }))
    }
    append('user', text, text.startsWith('/') ? 'command' : 'text')
    socket.current.send(JSON.stringify({ type: 'input', payload: { data: text } }))
    setWorking(true)
    setInput('')
  }

  useEffect(() => {
    if (working || !controller || queue.length === 0) return
    if (socket.current?.readyState !== WebSocket.OPEN) return
    const [next, ...rest] = queue
    setQueue(rest)
    append('user', next, next.startsWith('/') ? 'command' : 'text')
    socket.current.send(JSON.stringify({ type: 'input', payload: { data: next } }))
    setWorking(true)
  }, [working, controller, queue])

  const interrupt = () => {
    if (socket.current?.readyState !== WebSocket.OPEN) return
    socket.current.send(JSON.stringify({ type: 'control', payload: { action: controller ? 'interrupt' : 'takeover' } }))
  }

  const respond = (approved: boolean) => {
    if (!permission?.requestId || socket.current?.readyState !== WebSocket.OPEN) return
    socket.current.send(
      JSON.stringify({
        type: 'permission-response',
        payload: { request_id: permission.requestId, decision: approved ? 'approved' : 'denied' },
      }),
    )
    setPermission(null)
  }

  useEffect(() => {
    if (!typingOwner) return
    const timer = setTimeout(() => setTypingOwner(''), 1800)
    return () => clearTimeout(timer)
  }, [typingOwner])

  useEffect(() => {
    if (!conversationId || connected) {
      setReadonlyMessages([])
      return
    }
    let cancelled = false
    const load = () => {
      const client = new TandemeshClient(host, planeToken)
      client
        .conversationTranscript(conversationId)
        .then((result) => {
          if (!cancelled) setReadonlyMessages(result.items)
        })
        .catch(() => undefined)
      client
        .conversationRuntime(conversationId)
        .then((result) => {
          if (!cancelled) setNativeOwner(result.owner.kind)
        })
        .catch(() => undefined)
    }
    load()
    const timer = setInterval(load, 3000)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [conversationId, connected, host, planeToken])

  const openNativeProcesses = async () => {
    if (!conversation) return
    setNativeOpen(true)
    setNativeLoading(true)
    try {
      const result = await new TandemeshClient(host, planeToken).nativeProcesses(conversation.runtimeId ?? '')
      setNativeProcesses(result.items.filter((process) => process.kind !== 'server'))
    } catch {
      setNativeProcesses([])
    } finally {
      setNativeLoading(false)
    }
  }

  const takeoverNative = (process: NativeProcess) => {
    Alert.alert(t('live.nativeTakeoverTitle'), t('live.nativeTakeoverWarning'), [
      { text: t('common.cancel'), style: 'cancel' },
      {
        text: t('live.takeover'),
        style: 'destructive',
        onPress: () => {
          void (async () => {
            try {
              await new TandemeshClient(host, planeToken).nativeTakeover(conversationId ?? '', process.pid)
              setNativeOpen(false)
              await resumeConnection()
            } catch (nextError) {
              notifyError(nextError instanceof Error ? nextError.message : t('live.connectionFailed'))
            }
          })()
        },
      },
    ])
  }

  return (
    <Modal visible={visible} animationType="slide" onRequestClose={onClose}>
      {/* The composer rides up with the keyboard instead of hiding behind it. */}
      <KeyboardAvoidingView style={styles.root} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
        <View style={[styles.header, { paddingTop: top + 10 }]}>
          {onOpenSessions ? (
            <Pressable onPress={onOpenSessions} hitSlop={10} style={styles.infoButton} accessibilityLabel={t('live.switchConversation')}>
              <List color={colors.muted} size={21} />
            </Pressable>
          ) : null}
          <View style={styles.fill}>
            <Text style={styles.title} numberOfLines={1}>{conversation?.title ?? t('live.title')}</Text>
            <View style={styles.subtitleRow}>
              <StatusDot tone={!connected ? 'off' : permission ? 'warn' : working ? 'busy' : 'ok'} />
              <Text style={[styles.subtitle, styles.statusLabel]} numberOfLines={1}>
                {!connected
                  ? t('live.statusOffline')
                  : permission
                    ? t('live.activityWaiting')
                    : working
                      ? t('live.activityWorking')
                      : t('live.statusOnline')}
              </Text>
              <Text style={[styles.subtitle, styles.fill]} numberOfLines={1}>
                {[conversation?.runtimeId ?? 'agent', conversation?.cwd?.split(/[\\/]/).filter(Boolean).pop()].filter(Boolean).join(' · ')}
              </Text>
            </View>
          </View>
          <Pressable onPress={() => setDetailOpen(true)} hitSlop={10} accessibilityLabel={t('live.details')} style={styles.infoButton}>
            <Info color={colors.muted} size={20} />
          </Pressable>
          <Pressable onPress={onClose} hitSlop={10} accessibilityLabel={t('live.close')}>
            <X color={colors.muted} size={20} />
          </Pressable>
        </View>

        <ScrollView
          ref={scroll}
          style={styles.list}
          contentContainerStyle={chatListStyle}
          onContentSizeChange={() => scroll.current?.scrollToEnd({ animated: true })}
        >
          {messages.length === 0 && <Text style={styles.empty}>{t('live.empty')}</Text>}
          {messages.length === 0 && readonlyMessages.length > 0 && (
            <View style={styles.readonlyBanner}>
              <Text style={styles.readonlyBannerText}>
                {nativeOwner === 'terminal' ? t('live.terminalReadOnly') : t('live.nativeReadOnly')}
              </Text>
            </View>
          )}
          {!connected && nativeOwner === 'terminal' ? (
            <Button
              label={t('live.nativeTakeover')}
              size="sm"
              onPress={() => void openNativeProcesses()}
              style={styles.nativeTakeoverButton}
            />
          ) : null}
          {messages.length === 0 &&
            readonlyMessages.map((message, index) => (
              <ChatMessage
                key={`history-${index}`}
                item={{ id: `history-${index}`, role: message.role === 'user' ? 'user' : 'assistant', kind: 'text', text: message.text }}
              />
            ))}
          {messages.map((message) =>
            message.kind === 'turn-start' || message.kind === 'turn-end' ? null : (
              <ChatMessage key={message.id} item={message as ChatItem} />
            ),
          )}
          {working && <ChatWorking label={t('live.working')} />}
        </ScrollView>

        {typingOwner ? (
          <View style={styles.typingBar}>
            <Text style={styles.typingText}>
              {typingOwner === 'terminal'
                ? t('live.terminalTyping')
                : typingOwner === 'web'
                  ? t('live.webTyping')
                  : t('live.otherTyping')}
            </Text>
          </View>
        ) : null}

        {!controller && (
          <View style={styles.leaseBar}>
            <Text style={styles.leaseText}>
              {leaseOwner === 'terminal'
                ? t('live.terminalControls')
                : leaseOwner === 'web'
                  ? t('live.webControls')
                  : t('live.otherControls')}
            </Text>
            <Button
              label={t('live.takeover')}
              variant="primary"
              size="sm"
              onPress={() => socket.current?.send(JSON.stringify({ type: 'control', payload: { action: 'takeover' } }))}
            />
          </View>
        )}

        {permission && (
          <View style={styles.permissionBar}>
            <ShieldQuestion color={colors.fg} size={16} />
            <Text style={styles.permissionText}>{t('live.permissionPrompt')}</Text>
            <Button label={t('live.approve')} variant="primary" size="sm" onPress={() => respond(true)} />
            <Button label={t('live.deny')} variant="danger" size="sm" onPress={() => respond(false)} />
          </View>
        )}

        {conversationId && !connected && (
        <View style={styles.reconnectBar}>
          <Text style={styles.reconnectText}>{t('live.disconnected')}</Text>
          <Button
            label={resuming ? t('live.resuming') : t('live.reconnect')}
            variant="primary"
            size="sm"
            loading={resuming}
            onPress={() => void resumeConnection()}
          />
        </View>
      )}

      {input.startsWith('/') && !input.includes(' ') && (
        <View style={styles.suggestions}>
          {commands.map((command) => (
            <Pressable key={command} style={styles.suggestionRow} onPress={() => applyCommand(command)}>
              <Text style={styles.suggestionText}>{command}</Text>
            </Pressable>
          ))}
        </View>
      )}
      {/@([^\s@]*)$/.test(input) && files.length > 0 && (
        <View style={styles.suggestions}>
          {files.slice(0, 8).map((file) => (
            <Pressable key={file.path} style={styles.suggestionRow} onPress={() => applyFile(file)}>
              <Text style={styles.suggestionText}>@{file.rel}</Text>
            </Pressable>
          ))}
        </View>
      )}

      <ChatComposer
        value={input}
        onChange={updateInput}
        onSend={send}
        onKeyPress={(event) => {
          const key = event.nativeEvent.key
          if (key === '/' || key === '\\\\') setCommandOpen(true)
        }}
        placeholder={t('live.placeholder')}
        onStop={working ? interrupt : undefined}
        note={queue.length > 0 ? `${queue.length} ${t('live.queued')}` : undefined}
        toolbar={
          // Each chip shows what is in effect; a setting the session does not report has no
          // chip: an ACP agent offers its models but no permission or sandbox mode.
          <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.chipScroll}>
            {currentModel || runtimeModels.length > 0 ? (
              <ComposerChip label={modelLabel(currentModel)} onPress={() => setPicker('model')} accessibilityLabel={t('live.model')} />
            ) : null}
            {permissionMode ? (
              <ComposerChip label={modeLabel('permission', permissionMode)} onPress={() => setPicker('permission')} accessibilityLabel={t('live.permissionMode')} />
            ) : null}
            {sandboxMode ? (
              <ComposerChip label={modeLabel('sandbox', sandboxMode)} onPress={() => setPicker('sandbox')} accessibilityLabel={t('live.sandboxMode')} />
            ) : null}
          </ScrollView>
        }
      />
      </KeyboardAvoidingView>

      <Modal visible={detailOpen} transparent animationType="slide" onRequestClose={() => setDetailOpen(false)}>
        <Pressable style={styles.detailBackdrop} onPress={() => setDetailOpen(false)}>
          <View style={styles.detailSheet}>
            <Text style={styles.detailTitle}>{t('live.details')}</Text>
            <Text style={styles.detailRow}>{t('live.detail.runtime')} · {conversation?.runtimeId ?? '—'}</Text>
            <Text style={styles.detailRow}>{t('live.detail.agent')} · {agentName(conversation?.agentId) || '—'}</Text>
            <Text style={styles.detailRow}>{t('live.detail.cwd')} · {conversation?.cwd ?? '—'}</Text>
            <Text style={styles.detailRow}>{t('live.detail.status')} · {connected ? t('live.connected') : t('live.disconnected')}</Text>
            <Text style={styles.detailRow}>{t('live.detail.model')} · {modelLabel(currentModel)}</Text>
            {permissionMode ? <Text style={styles.detailRow}>{t('live.permissionMode')} · {modeLabel('permission', permissionMode)}</Text> : null}
            {sandboxMode ? <Text style={styles.detailRow}>{t('live.sandboxMode')} · {modeLabel('sandbox', sandboxMode)}</Text> : null}
          </View>
        </Pressable>
      </Modal>

      <Modal visible={picker !== null} transparent animationType="slide" onRequestClose={() => setPicker(null)}>
        <Pressable style={styles.detailBackdrop} onPress={() => setPicker(null)}>
          <View style={styles.detailSheet}>
            <Text style={styles.detailTitle}>
              {picker === 'model' ? t('live.model') : picker === 'permission' ? t('live.permissionMode') : t('live.sandboxMode')}
            </Text>
            <ScrollView style={styles.choiceList}>
              {picker && choices(picker).length === 0 ? <Text style={styles.detailRow}>{t('live.noModels')}</Text> : null}
              {picker &&
                choices(picker).map((value) => {
                  const active =
                    (picker === 'model' && currentModel === value) ||
                    (picker === 'permission' && permissionMode === value) ||
                    (picker === 'sandbox' && sandboxMode === value)
                  return (
                    <Pressable
                      key={value}
                      style={({ pressed }) => [styles.choice, pressed && styles.choicePressed]}
                      onPress={() => {
                        if (!active) {
                          if (picker === 'model') {
                            setCurrentModel(value)
                            sendConfig({ model: value })
                          } else if (picker === 'permission') {
                            setPermissionMode(value)
                            sendConfig({ permissionMode: value })
                          } else {
                            setSandboxMode(value)
                            sendConfig({ sandboxMode: value })
                          }
                        }
                        setPicker(null)
                      }}
                    >
                      <Text style={[styles.choiceText, active && styles.choiceActive]} numberOfLines={1}>
                        {picker === 'model' ? modelLabel(value) : modeLabel(picker, value)}
                      </Text>
                      {active ? <Check color={colors.fg} size={16} /> : null}
                    </Pressable>
                  )
                })}
            </ScrollView>
          </View>
        </Pressable>
      </Modal>

      <Modal visible={commandOpen} transparent animationType="slide" onRequestClose={() => setCommandOpen(false)}>
        <Pressable style={styles.detailBackdrop} onPress={() => setCommandOpen(false)}>
          <View style={styles.detailSheet}>
            <Text style={styles.detailTitle}>{t('live.commands')}</Text>
            {commands.map((command) => (
              <Pressable
                key={command}
                style={styles.suggestionRow}
                onPress={() => {
                  applyCommand(command)
                  setCommandOpen(false)
                }}
              >
                <Text style={styles.suggestionText}>{command}</Text>
              </Pressable>
            ))}
          </View>
        </Pressable>
      </Modal>

      <Modal visible={fileOpen} transparent animationType="slide" onRequestClose={() => setFileOpen(false)}>
        <Pressable style={styles.detailBackdrop} onPress={() => setFileOpen(false)}>
          <View style={styles.detailSheet}>
            <Text style={styles.detailTitle}>{t('live.files')}</Text>
            {files.length === 0 ? <Text style={styles.detailRow}>{t('live.noFiles')}</Text> : null}
            {files.slice(0, 12).map((file) => (
              <Pressable
                key={file.path}
                style={styles.suggestionRow}
                onPress={() => {
                  applyFile(file)
                  setFileOpen(false)
                }}
              >
                <Text style={styles.suggestionText}>@{file.rel}</Text>
              </Pressable>
            ))}
          </View>
        </Pressable>
      </Modal>

      <Modal visible={nativeOpen} transparent animationType="slide" onRequestClose={() => setNativeOpen(false)}>
        <Pressable style={styles.detailBackdrop} onPress={() => setNativeOpen(false)}>
          <View style={styles.detailSheet}>
            <Text style={styles.detailTitle}>{t('live.nativeTakeover')}</Text>
            {nativeLoading ? <Text style={styles.detailRow}>{t('live.nativeScanning')}</Text> : null}
            {nativeProcesses.map((process) => (
              <Pressable key={process.pid} style={styles.suggestionRow} onPress={() => takeoverNative(process)}>
                <Text style={styles.suggestionText}>{process.kind.toUpperCase()} · PID {process.pid}</Text>
                <Text style={styles.detailRow} numberOfLines={2}>{process.command}</Text>
              </Pressable>
            ))}
            {!nativeLoading && nativeProcesses.length === 0 ? (
              <Text style={styles.detailRow}>{t('live.noNativeProcess')}</Text>
            ) : null}
          </View>
        </Pressable>
      </Modal>
      {children}
    </Modal>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    root: { flex: 1, backgroundColor: c.bg },
    fill: { flex: 1 },
    header: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      paddingHorizontal: 16,
      paddingTop: 18,
      paddingBottom: 12,
      borderBottomWidth: 1,
      borderBottomColor: c.line,
      gap: 12,
    },
    title: { color: c.fg, fontSize: 19, fontWeight: '600' },
    subtitleRow: { flexDirection: 'row', alignItems: 'center', gap: 6, marginTop: 3 },
    subtitle: { color: c.muted, fontSize: 11 },
    statusLabel: { color: c.fgSoft, fontWeight: '600' },
    list: { flex: 1 },
    empty: { color: c.muted, textAlign: 'center', marginTop: 32, fontSize: 12 },
    permissionBar: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      marginHorizontal: 12,
      marginBottom: 6,
      borderRadius: 8,
      borderWidth: 1,
      borderColor: tint(c.err, 0.35),
      backgroundColor: tint(c.err, 0.12),
      padding: 8,
    },
    permissionText: { color: c.fg, fontSize: 11, flex: 1 },
    leaseBar: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      marginHorizontal: 12,
      marginBottom: 6,
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      padding: 8,
    },
    leaseText: { color: c.muted, fontSize: 11, flex: 1 },
    typingBar: { paddingHorizontal: 16, paddingVertical: 5 },
    typingText: { color: c.muted, fontSize: 10.5, fontStyle: 'italic' },
    readonlyBanner: { borderRadius: 6, backgroundColor: c.panel2, paddingHorizontal: 10, paddingVertical: 7, marginBottom: 10 },
    readonlyBannerText: { color: c.muted, fontSize: 10.5, textAlign: 'center' },
    nativeTakeoverButton: { alignSelf: 'flex-start', marginBottom: 10 },
    reconnectBar: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 10,
      borderTopWidth: 1,
      borderTopColor: c.line,
      backgroundColor: c.panel2,
      paddingHorizontal: 14,
      paddingVertical: 9,
    },
    reconnectText: { flex: 1, color: c.muted, fontSize: 11.5 },
    infoButton: { padding: 2 },
    suggestions: {      borderTopWidth: 1,
      borderTopColor: c.line,
      backgroundColor: c.panel2,
      paddingVertical: 4,
      maxHeight: 210,
    },
    suggestionRow: { paddingHorizontal: 16, paddingVertical: 8 },
    suggestionText: { color: c.fg, fontSize: 12.5 },
    detailBackdrop: { flex: 1, backgroundColor: 'rgba(0,0,0,0.5)', justifyContent: 'flex-end' },
    detailSheet: {
      ...DIALOG_WIDTH,
      backgroundColor: c.bg,
      borderTopLeftRadius: 18,
      borderTopRightRadius: 18,
      padding: 18,
      paddingBottom: 32,
      gap: 6,
    },
    detailTitle: { color: c.fg, fontSize: 18, fontWeight: '600', marginBottom: 6 },
    detailRow: { color: c.muted, fontSize: 11.5, marginTop: 2 },
    chipScroll: { gap: 6, alignItems: 'center' },
    choiceList: { maxHeight: 360, marginTop: 4 },
    choice: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 10,
      paddingVertical: 12,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: c.line,
    },
    choicePressed: { opacity: 0.6 },
    choiceText: { flex: 1, color: c.fgSoft, fontSize: 14 },
    choiceActive: { color: c.fg, fontWeight: '600' },
  })
