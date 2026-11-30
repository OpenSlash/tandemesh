import { useEffect, useMemo, useRef, useState } from 'react'
import {
  ActivityIndicator,
  Alert,
  Keyboard,
  Modal,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native'
import { Bot, Info, List, Send, ShieldQuestion, Square, X } from 'lucide-react-native'
import { useTheme, type ThemeColors } from '../lib/theme'
import { useI18n } from '../lib/i18n'
import { isNetworkError, userFacingError } from '../lib/errors'
import { removePreference } from '../lib/preferences'
import { useSession } from '../lib/SessionContext'
import { TandemeshClient, type Conversation, type FileEntry, type NativeProcess, type TranscriptMessage } from '../lib/api'

type Role = 'user' | 'assistant' | 'system' | 'permission'
type Kind = 'text' | 'thinking' | 'tool' | 'plan' | 'command' | 'permission' | 'turn-start' | 'turn-end'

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

function ThinkingRow({ text, color }: { text: string; color: string }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  return (
    <View style={{ marginLeft: 38 }}>
      <Pressable onPress={() => setOpen((value) => !value)}>
        <Text style={{ color, fontSize: 11 }}>{open ? '▾' : '▸'} {t('live.thinkingLabel')}</Text>
      </Pressable>
      {open ? <Text style={{ color, fontSize: 11, fontStyle: 'italic', marginTop: 4 }}>{text}</Text> : null}
    </View>
  )
}

export function LiveSessionPanel({
  visible,
  onClose,
  hostId,
  conversationId,
  conversation,
  onOpenSessions,
}: {
  visible: boolean
  onClose: () => void
  hostId?: string
  conversationId?: string
  conversation?: Conversation
  onOpenSessions?: () => void
}) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const { host, token: planeToken } = useSession()
  const styles = useMemo(() => makeStyles(colors), [colors])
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
  const [connecting, setConnecting] = useState(false)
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
  const [permissionMode, setPermissionMode] = useState('default')
  const [sandboxMode, setSandboxMode] = useState('')
  const [runtimeModels, setRuntimeModels] = useState<string[]>([])
  const [files, setFiles] = useState<FileEntry[]>([])
  const [mention, setMention] = useState<string | null>(null)
  const [showCommands, setShowCommands] = useState(false)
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
    setConnecting(true)
    const effectiveURL = targetURL.trim()
    const effectiveToken = targetToken.trim()
    let target = effectiveURL
    if (effectiveToken) target += (target.includes('?') ? '&' : '?') + 'token=' + encodeURIComponent(effectiveToken)
    try {
      const next = new WebSocket(target)
      socket.current = next
      next.onopen = () => {
        setConnected(true)
        setConnecting(false)
      }
      next.onerror = () => {
        notifyError(t('live.connectionFailed'))
        setConnecting(false)
      }
      next.onclose = () => {
        setConnected(false)
        setConnecting(false)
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
          const catalog = Array.isArray(payload?.runtime_catalog) ? payload.runtime_catalog : []
          const models = catalog.flatMap((item: any) => (Array.isArray(item?.models) ? item.models : [])).map((model: any) => String(model?.id ?? model?.name ?? '')).filter(Boolean)
          if (models.length > 0) setRuntimeModels([...new Set(models)])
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
        if (msg.type === 'error') notifyError(String(msg.payload?.message ?? t('live.unknownError')))
      }
    } catch (nextError) {
      notifyError(nextError instanceof Error ? nextError.message : String(nextError))
      setConnecting(false)
    }
  }

  useEffect(() => {
    if (hostId) setActiveHostId(hostId)
  }, [hostId])

  const resumeConnection = async (attempt = 0) => {
    if (!conversationId) return
    setResuming(true)
    try {
      const conversation = await new TandemeshClient(host, planeToken).resumeConversation(conversationId)
      if (conversation.hostId) setActiveHostId(conversation.hostId)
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

  const sendConfig = (patch: { model?: string; permissionMode?: string; sandboxMode?: string }) => {
    if (socket.current?.readyState !== WebSocket.OPEN) return
    socket.current.send(
      JSON.stringify({
        type: 'session-config',
        payload: {
          apply_model: patch.model !== undefined,
          model: patch.model ?? currentModel,
          permission_mode: patch.permissionMode ?? permissionMode,
          sandbox_mode: patch.sandboxMode ?? sandboxMode,
        },
      }),
    )
  }

  const updateInput = (value: string) => {
    setInput(value)
    const commandMode = /[\/\\／＼⁄∕]/.test(value) && !value.includes(' ')
    setShowCommands(commandMode)
    if (commandMode) Keyboard.dismiss()
    setCommandOpen(commandMode)
    const match = value.match(/[@＠]([^\s@]*)$/)
    if (match && conversation?.cwd) {
      const query = match[1]
      setMention(query)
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
      setMention(null)
      setFileOpen(false)
      setFiles([])
    }
  }

  const applyFile = (file: FileEntry) => {
    const at = input.lastIndexOf('@')
    setInput(`${input.slice(0, at)}@${file.rel} `)
    setMention(null)
    setFiles([])
  }

  const commands = ['/clear', '/compact', '/model', '/permissions', '/help']
  const applyCommand = (command: string) => {
    setInput(`${command} `)
    setShowCommands(false)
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
      <View style={styles.root}>
        <View style={styles.header}>
          {onOpenSessions ? (
            <Pressable onPress={onOpenSessions} hitSlop={10} style={styles.infoButton} accessibilityLabel={t('live.switchConversation')}>
              <List color={colors.textMuted} size={21} />
            </Pressable>
          ) : null}
          <View style={{ flex: 1 }}>
            <Text style={styles.title} numberOfLines={1}>{conversation?.title ?? t('live.title')}</Text>
            <Text style={styles.subtitle} numberOfLines={1}>
              {conversation?.runtimeId ?? 'agent'} · {conversation?.cwd ?? ''} · {connected ? t('live.connected') : t('live.disconnected')}
            </Text>
          </View>
          <Pressable onPress={() => setDetailOpen(true)} hitSlop={10} accessibilityLabel={t('live.details')} style={styles.infoButton}>
            <Info color={colors.textMuted} size={20} />
          </Pressable>
          <Pressable onPress={onClose} hitSlop={10} accessibilityLabel={t('live.close')}>
            <X color={colors.textMuted} size={20} />
          </Pressable>
        </View>

        <ScrollView
          ref={scroll}
          style={styles.list}
          contentContainerStyle={styles.listContent}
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
            <Pressable style={styles.nativeTakeoverButton} onPress={() => void openNativeProcesses()}>
              <Text style={styles.nativeTakeoverText}>{t('live.nativeTakeover')}</Text>
            </Pressable>
          ) : null}
          {messages.length === 0 &&
            readonlyMessages.map((message, index) => (
              <View key={`history-${index}`} style={styles.readonlyRow}>
                <Text style={styles.readonlyRole}>{message.role === 'user' ? 'YOU' : 'AGENT'}</Text>
                <Text style={styles.readonlyText}>{message.text}</Text>
              </View>
            ))}
          {messages.map((message) => {
            if (message.kind === 'turn-start') {
              return null
            }
            if (message.kind === 'turn-end') return null
            if (message.role === 'user') {
              return (
                <View key={message.id} style={styles.userRow}>
                  <View style={[styles.userBubble, message.kind === 'command' && styles.commandBubble]}>
                    <Text style={styles.userText}>{message.text}</Text>
                  </View>
                </View>
              )
            }
            if (message.role === 'permission') {
              return (
                <View key={message.id} style={styles.permissionBubble}>
                  <ShieldQuestion color={colors.text} size={14} />
                  <Text style={styles.bubbleText}>{message.text}</Text>
                </View>
              )
            }
            if (message.kind === 'thinking') {
              return <ThinkingRow key={message.id} text={message.text} color={colors.textMuted} />
            }
            if (message.kind === 'tool') {
              return (
                <View key={message.id} style={styles.toolCard}>
                  <Text style={styles.toolLabel}>{t('live.toolLabel')}</Text>
                  <Text style={styles.toolText}>{message.text}</Text>
                </View>
              )
            }
            if (message.kind === 'plan') {
              return (
                <View key={message.id} style={styles.planCard}>
                  <Text style={styles.planText}>{message.text}</Text>
                </View>
              )
            }
            if (message.role === 'system') {
              return (
                <Text key={message.id} style={styles.systemText}>
                  {message.kind.toUpperCase()}
                </Text>
              )
            }
            return (
              <View key={message.id} style={styles.assistantRow}>
                <View style={styles.agentAvatar}>
                  <Bot color={colors.textMuted} size={13} />
                </View>
                <Text style={styles.assistantText}>{message.text}</Text>
              </View>
            )
          })}
          {working && (
            <View style={styles.workingRow}>
              <ActivityIndicator color={colors.textMuted} size="small" />
              <Text style={styles.workingText}>{t('live.working')}</Text>
            </View>
          )}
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
            <Pressable
              style={styles.leaseButton}
              onPress={() => socket.current?.send(JSON.stringify({ type: 'control', payload: { action: 'takeover' } }))}
            >
              <Text style={styles.leaseButtonText}>{t('live.takeover')}</Text>
            </Pressable>
          </View>
        )}

        {permission && (
          <View style={styles.permissionBar}>
            <ShieldQuestion color={colors.text} size={16} />
            <Text style={styles.permissionText}>{t('live.permissionPrompt')}</Text>
            <Pressable style={styles.approve} onPress={() => respond(true)}>
              <Text style={styles.approveText}>{t('live.approve')}</Text>
            </Pressable>
            <Pressable style={styles.deny} onPress={() => respond(false)}>
              <Text style={styles.denyText}>{t('live.deny')}</Text>
            </Pressable>
          </View>
        )}

        {conversationId && !connected && (
        <View style={styles.reconnectBar}>
          <Text style={styles.reconnectText}>{t('live.disconnected')}</Text>
          <Pressable style={styles.reconnectButton} disabled={resuming} onPress={() => void resumeConnection()}>
            <Text style={styles.reconnectButtonText}>{resuming ? t('live.resuming') : t('live.reconnect')}</Text>
          </Pressable>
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

      <View style={styles.composerShell}>
        <TextInput
          style={styles.composerInput}
          value={input}
          onChangeText={updateInput}
          onKeyPress={(event) => {
            const key = event.nativeEvent.key
            if (key === '/' || key === '\\\\') setCommandOpen(true)
          }}
          placeholder={t('live.placeholder')}
          placeholderTextColor={colors.textMuted}
          multiline
        />
        <View style={styles.composerToolbar}>
          <Pressable style={styles.configChip} onPress={() => setPicker('model')}>
            <Text style={styles.configChipText}>{t('live.model')}</Text>
          </Pressable>
          <Pressable style={styles.configChip} onPress={() => setPicker('permission')}>
            <Text style={styles.configChipText}>{t('live.permissionMode')}</Text>
          </Pressable>
          <Pressable style={styles.configChip} onPress={() => setPicker('sandbox')}>
            <Text style={styles.configChipText}>{t('live.sandboxMode')}</Text>
          </Pressable>
          {queue.length > 0 ? <Text style={styles.queueText}>{queue.length} {t('live.queued')}</Text> : null}
          <View style={{ flex: 1 }} />
          {working && (
            <Pressable onPress={interrupt} hitSlop={8} style={styles.iconButton}>
              <Square color={colors.textMuted} size={18} />
            </Pressable>
          )}
          <Pressable onPress={send} disabled={!input.trim()} style={[styles.sendButton, !input.trim() && styles.sendButtonDisabled]}>
            <Send color={colors.accentText} size={20} />
          </Pressable>
        </View>
      </View>
      </View>

      <Modal visible={detailOpen} transparent animationType="slide" onRequestClose={() => setDetailOpen(false)}>
        <Pressable style={styles.detailBackdrop} onPress={() => setDetailOpen(false)}>
          <View style={styles.detailSheet}>
            <Text style={styles.detailTitle}>{t('live.details')}</Text>
            <Text style={styles.detailRow}>runtime · {conversation?.runtimeId ?? '—'}</Text>
            <Text style={styles.detailRow}>agent · {conversation?.agentId ?? '—'}</Text>
            <Text style={styles.detailRow}>cwd · {conversation?.cwd ?? '—'}</Text>
            <Text style={styles.detailRow}>status · {connected ? t('live.connected') : t('live.disconnected')}</Text>
            <Text style={styles.detailRow}>model · {currentModel || 'default'}</Text>
            <Text style={styles.detailRow}>permission · {permissionMode}</Text>
            <Text style={styles.detailRow}>sandbox · {sandboxMode || 'default'}</Text>
          </View>
        </Pressable>
      </Modal>

      <Modal visible={picker !== null} transparent animationType="slide" onRequestClose={() => setPicker(null)}>
        <Pressable style={styles.detailBackdrop} onPress={() => setPicker(null)}>
          <View style={styles.detailSheet}>
            <Text style={styles.detailTitle}>
              {picker === 'model' ? t('live.model') : picker === 'permission' ? t('live.permissionMode') : t('live.sandboxMode')}
            </Text>
            <View style={styles.chipRow}>
              {(picker === 'model'
                ? runtimeModels.length
                  ? runtimeModels
                  : ['default', 'deepseek-v4-pro', 'gpt-5', 'claude-sonnet-4-5']
                : picker === 'permission'
                  ? ['default', 'acceptEdits', 'plan', 'dontAsk', 'bypassPermissions']
                  : ['read-only', 'workspace-write', 'danger-full-access']
              ).map((value) => {
                const active =
                  (picker === 'model' && currentModel === value) ||
                  (picker === 'permission' && permissionMode === value) ||
                  (picker === 'sandbox' && sandboxMode === value)
                return (
                  <Pressable
                    key={value}
                    style={[styles.chip, active && styles.chipActive]}
                    onPress={() => {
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
                      setPicker(null)
                    }}
                  >
                    <Text style={styles.chipText}>{value}</Text>
                  </Pressable>
                )
              })}
            </View>
          </View>
        </Pressable>
      </Modal>

      <Modal visible={commandOpen} transparent animationType="slide" onRequestClose={() => setCommandOpen(false)}>
        <Pressable style={styles.detailBackdrop} onPress={() => setCommandOpen(false)}>
          <View style={styles.detailSheet}>
            <Text style={styles.detailTitle}>Commands</Text>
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
            <Text style={styles.detailTitle}>Files</Text>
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
    </Modal>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    root: { flex: 1, backgroundColor: c.background },
    header: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      paddingHorizontal: 16,
      paddingTop: 18,
      paddingBottom: 12,
      borderBottomWidth: 1,
      borderBottomColor: c.border,
      gap: 12,
    },
    title: { color: c.text, fontSize: 19, fontWeight: '600' },
    subtitle: { color: c.textMuted, fontSize: 11, marginTop: 3 },
    list: { flex: 1 },
    listContent: { paddingHorizontal: 12, paddingVertical: 6, gap: 8 },
    empty: { color: c.textMuted, textAlign: 'center', marginTop: 32, fontSize: 12 },
    userRow: { alignItems: 'flex-end' },
    userBubble: {
      maxWidth: '85%',
      borderRadius: 14,
      backgroundColor: c.userBubble,
      paddingHorizontal: 13,
      paddingVertical: 9,
    },
    commandBubble: { borderRadius: 8 },
    userText: { color: c.text, fontSize: 13, lineHeight: 19 },
    permissionBubble: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
      alignSelf: 'center',
      backgroundColor: c.dangerBg,
      borderWidth: 1,
      borderColor: c.dangerBorder,
      borderRadius: 8,
      paddingHorizontal: 10,
      paddingVertical: 7,
    },
    bubbleText: { color: c.text, fontSize: 12, lineHeight: 17, flexShrink: 1 },
    turnDivider: { flexDirection: 'row', alignItems: 'center', gap: 8, marginVertical: 4 },
    turnLine: { flex: 1, height: StyleSheet.hairlineWidth, backgroundColor: c.border },
    turnLabel: { color: c.textMuted, fontSize: 9, textTransform: 'uppercase', letterSpacing: 1 },
    toolCard: {
      marginLeft: 38,
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.border,
      backgroundColor: c.surfaceAlt,
      paddingHorizontal: 10,
      paddingVertical: 7,
    },
    toolLabel: { color: c.textMuted, fontSize: 9, textTransform: 'uppercase', letterSpacing: 1, marginBottom: 3 },
    toolText: { color: c.textMuted, fontSize: 11, fontFamily: 'monospace' },
    planCard: {
      marginLeft: 38,
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.border,
      paddingHorizontal: 10,
      paddingVertical: 7,
    },
    planText: { color: c.text, fontSize: 11.5 },
    systemText: { marginLeft: 38, color: c.textMuted, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1 },
    assistantRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 8 },
    agentAvatar: {
      width: 24,
      height: 24,
      borderRadius: 12,
      borderWidth: 1,
      borderColor: c.border,
      alignItems: 'center',
      justifyContent: 'center',
      marginTop: 1,
    },
    assistantText: { flex: 1, color: c.text, fontSize: 13, lineHeight: 20 },
    workingRow: { flexDirection: 'row', alignItems: 'center', gap: 8, marginLeft: 38, paddingVertical: 6 },
    workingText: { color: c.textMuted, fontSize: 11.5 },
    queueText: { color: c.textMuted, fontSize: 10.5 },
    permissionBar: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      marginHorizontal: 12,
      marginBottom: 6,
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.dangerBorder,
      backgroundColor: c.dangerBg,
      padding: 8,
    },
    permissionText: { color: c.text, fontSize: 11, flex: 1 },
    leaseBar: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      marginHorizontal: 12,
      marginBottom: 6,
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.borderStrong,
      backgroundColor: c.surfaceAlt,
      padding: 8,
    },
    leaseText: { color: c.textMuted, fontSize: 11, flex: 1 },
    typingBar: { paddingHorizontal: 16, paddingVertical: 5 },
    typingText: { color: c.textMuted, fontSize: 10.5, fontStyle: 'italic' },
    readonlyBanner: { borderRadius: 7, backgroundColor: c.surfaceAlt, paddingHorizontal: 10, paddingVertical: 7, marginBottom: 10 },
    readonlyBannerText: { color: c.textMuted, fontSize: 10.5, textAlign: 'center' },
    readonlyRow: { marginBottom: 12 },
    readonlyRole: { color: c.textMuted, fontSize: 9, fontWeight: '700', marginBottom: 3 },
    readonlyText: { color: c.text, fontSize: 13, lineHeight: 20 },
    nativeTakeoverButton: { alignSelf: 'flex-start', borderRadius: 7, borderWidth: 1, borderColor: c.border, backgroundColor: c.surfaceAlt, paddingHorizontal: 10, paddingVertical: 7, marginBottom: 10 },
    nativeTakeoverText: { color: c.text, fontSize: 11.5 },
    leaseButton: { backgroundColor: c.accent, borderRadius: 6, paddingHorizontal: 10, paddingVertical: 6 },
    leaseButtonText: { color: c.text, fontSize: 11, fontWeight: '600' },
    approve: { backgroundColor: c.accent, borderRadius: 6, paddingHorizontal: 10, paddingVertical: 6 },
    approveText: { color: c.text, fontSize: 11, fontWeight: '600' },
    deny: { borderWidth: 1, borderColor: c.borderStrong, borderRadius: 6, paddingHorizontal: 10, paddingVertical: 6 },
    denyText: { color: c.textMuted, fontSize: 11 },
    reconnectBar: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 10,
      borderTopWidth: 1,
      borderTopColor: c.border,
      backgroundColor: c.surfaceAlt,
      paddingHorizontal: 14,
      paddingVertical: 9,
    },
    reconnectText: { flex: 1, color: c.textMuted, fontSize: 11.5 },
    reconnectButton: { backgroundColor: c.accent, borderRadius: 6, paddingHorizontal: 11, paddingVertical: 6 },
    reconnectButtonText: { color: c.accentText, fontSize: 11, fontWeight: '600' },
    composerShell: {
      marginHorizontal: 12,
      marginBottom: 12,
      marginTop: 6,
      borderRadius: 22,
      borderWidth: 1,
      borderColor: c.borderStrong,
      backgroundColor: c.surface,
      paddingHorizontal: 12,
      paddingTop: 10,
      paddingBottom: 8,
    },
    composerInput: {
      color: c.text,
      fontSize: 14,
      lineHeight: 20,
      minHeight: 38,
      maxHeight: 120,
      padding: 0,
    },
    composerToolbar: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
      marginTop: 8,
    },
    composer: {      flexDirection: 'row',
      alignItems: 'flex-end',
      gap: 8,
      borderTopWidth: 1,
      borderTopColor: c.border,
      paddingHorizontal: 12,
      paddingVertical: 10,
      backgroundColor: c.surfaceAlt,
    },
    input: {
      flex: 1,
      maxHeight: 110,
      minHeight: 38,
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.borderStrong,
      backgroundColor: c.surface,
      color: c.text,
      fontSize: 13,
      paddingHorizontal: 10,
      paddingVertical: 8,
    },
    iconButton: { paddingBottom: 8, paddingHorizontal: 2 },
    infoButton: { padding: 2 },
    sendButton: {
      width: 42,
      height: 42,
      borderRadius: 21,
      backgroundColor: c.accent,
      alignItems: 'center',
      justifyContent: 'center',
      marginBottom: 2,
    },
    sendButtonDisabled: { opacity: 0.4 },
    configBar: {
      flexDirection: 'row',
      gap: 6,
      paddingHorizontal: 12,
      paddingTop: 8,
      borderTopWidth: 1,
      borderTopColor: c.border,
      backgroundColor: c.background,
    },
    configChip: {
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.border,
      backgroundColor: c.surfaceAlt,
      paddingHorizontal: 8,
      paddingVertical: 5,
    },
    configChipText: { color: c.textMuted, fontSize: 10.5 },
    suggestions: {      borderTopWidth: 1,
      borderTopColor: c.border,
      backgroundColor: c.surfaceAlt,
      paddingVertical: 4,
      maxHeight: 210,
    },
    suggestionRow: { paddingHorizontal: 16, paddingVertical: 8 },
    suggestionText: { color: c.text, fontSize: 12.5 },
    detailBackdrop: { flex: 1, backgroundColor: 'rgba(0,0,0,0.5)', justifyContent: 'flex-end' },
    detailSheet: {
      backgroundColor: c.background,
      borderTopLeftRadius: 18,
      borderTopRightRadius: 18,
      padding: 18,
      paddingBottom: 32,
      gap: 6,
    },
    detailTitle: { color: c.text, fontSize: 18, fontWeight: '600', marginBottom: 6 },
    detailRow: { color: c.textMuted, fontSize: 11.5, marginTop: 2 },
    detailLabel: { color: c.textMuted, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1, marginTop: 12 },
    chipRow: { flexDirection: 'row', flexWrap: 'wrap', gap: 6, marginTop: 6 },
    chip: { borderRadius: 6, borderWidth: 1, borderColor: c.border, paddingHorizontal: 9, paddingVertical: 6 },
    chipActive: { borderColor: c.accent, backgroundColor: c.surfaceAlt },
    chipText: { color: c.text, fontSize: 11 },
  })
