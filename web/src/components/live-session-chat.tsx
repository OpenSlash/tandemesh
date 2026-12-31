import { labels, useDirectQueue } from '../lib/useDirectQueue'
import { acpLabel, acpName, isMode, acpSelection, readACPSettings, type ACPSetting } from '../lib/acpSettings'
import { acpIcon } from './acp-icon'
import { mergeActivity } from '../lib/directActivity'
import { useEffect, useImperativeHandle, useRef, useState, type KeyboardEvent, type ReactNode, type RefObject } from 'react'
import { FileText, Paperclip, PlugZap, Search, SquareSlash, WifiOff, X } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Button } from './ui/button'
import { ChatHeader } from './chat-header'
import { SideToggle } from './side-dock'
import { LiveThread } from './live-thread'
import { Composer } from './composer'
import { Picker } from './ui/select'

export type ChatMessage = {
  id: number
  role: 'user' | 'assistant' | 'system' | 'permission'
  kind: 'text' | 'thinking' | 'activity' | 'tool' | 'command' | 'permission' | 'plan' | 'error' | 'turn-start' | 'turn-end'
  text: string
  requestId?: string
  /** The stored message, where the plane keeps one: what editing names. */
  key?: string
  /** On a tool: how it ended and what it printed, once it has. */
  result?: { status: string; output: string }
}

type WireMessage = {
  type: string
  payload?: Record<string, unknown>
}

type Suggestion = { value: string; label: string; hint?: string }

/** What is being completed: a command at the start, or an @file. */
type Completion = { kind: 'command' | 'file'; query: string; start: number; end: number }

function completionAt(text: string, caret: number): Completion | null {
  const before = text.slice(0, caret)
  const command = /^\/(\S*)$/.exec(before)
  if (command) return { kind: 'command', query: command[1], start: 0, end: caret }
  const file = /(^|\s)@(\S*)$/.exec(before)
  if (file) return { kind: 'file', query: file[2], start: caret - file[2].length - 1, end: caret }
  return null
}

// What was typed and not sent, by conversation, so looking at another one
// does not lose it. Memory only: it may hold anything.
const drafts = new Map<string, string>()

type ModelOption = { id: string; title?: string }

// The modes each native runtime takes (agent-bridge normalizes anything else away).
const PERMISSION_MODES: Record<string, string[]> = {
  codex: ['default', 'dontAsk', 'bypassPermissions'],
  claude: ['default', 'acceptEdits', 'plan', 'bypassPermissions'],
}
const SANDBOX_MODES = ['read-only', 'workspace-write', 'danger-full-access']

const nonEmpty = (value: unknown) => (typeof value === 'string' && value ? value : undefined)

/**
 * Reads what a keepalive frame says is in effect, and the models it offers. Only native
 * Codex and Claude sessions report permission and sandbox modes; ACP sessions cannot
 * switch them, so their pickers stay hidden.
 */
function configFrom(payload: Record<string, unknown> | undefined): {
  model?: string
  models?: ModelOption[]
  permissionMode?: string
  sandboxMode?: string
} {
  if (!payload) return {}
  const model = nonEmpty(payload.model)
  const permissionMode = nonEmpty(payload.permission_mode)
  const sandboxMode = nonEmpty(payload.sandbox_mode)
  const catalog = Array.isArray(payload.runtime_catalog) ? (payload.runtime_catalog as { models?: ModelOption[] }[]) : []
  const entry = catalog.find((item) => Array.isArray(item.models) && item.models.length > 0)
  return { model, permissionMode, sandboxMode, models: entry?.models?.filter((item) => item && typeof item.id === 'string') }
}

type Decoded = { role: ChatMessage['role']; kind: ChatMessage['kind']; text: string; append: boolean }

function decodeText(payload: Record<string, unknown> | undefined): Decoded | null {
  if (!payload) return null
  if (typeof payload.data === 'string') {
    const raw = payload.data
    try {
      const event = JSON.parse(raw) as Record<string, any>
      if (event.type === 'user' && event.message?.content) {
        // Array content carries tool results back to the agent; only its text
        // parts are what the user typed.
        const text = contentText(event.message.content)
        if (!text.trim()) return null
        return { role: 'user', kind: text.trimStart().startsWith('/') ? 'command' : 'text', text, append: false }
      }
      if (event.type === 'assistant' && Array.isArray(event.message?.content)) {
        return {
          role: 'assistant',
          kind: reasoning(event.message.content) ? 'thinking' : 'text',
          text: contentText(event.message.content),
          append: true,
        }
      }
      if (event.type === 'content_block_delta' && event.delta?.text) {
        return { role: 'assistant', kind: 'text', text: String(event.delta.text), append: true }
      }
      if (event.type === 'system' && event.content) {
        // What a command printed, a line at a time; history leaves it out too.
        if (String(event.content).includes('<local-command-')) return null
        return { role: 'system', kind: 'text', text: String(event.content), append: false }
      }
      return null
    } catch {
      // ACP adapters send plain text chunks, and their thinking flag is about the
      // text; on a native session's events it only says the agent is busy. Tool/command markers are
      // normalized by the live host.
      if (raw.trimStart().startsWith('[tool] ')) {
        return { role: 'assistant', kind: 'tool', text: raw.trimStart().slice(7), append: false }
      }
      return { role: 'assistant', kind: payload.thinking ? 'thinking' : 'text', text: raw, append: true }
    }
  }
  if (typeof payload.text === 'string') return { role: 'assistant', kind: 'text', text: payload.text, append: true }
  if (typeof payload.content === 'string') return { role: 'assistant', kind: 'text', text: payload.content, append: true }
  return null
}

function contentText(content: unknown): string {
  if (typeof content === 'string') return content
  if (!Array.isArray(content)) return ''
  return content
    .map((part) => (part && typeof part === 'object' && typeof (part as { text?: unknown }).text === 'string' ? (part as { text: string }).text : ''))
    .join('')
}

/** Whether an event's content is the agent's reasoning rather than its answer. */
function reasoning(content: { type?: string }[]) {
  return content.length > 0 && content.every((part) => part?.type === 'reasoning' || part?.type === 'thinking')
}

/** Whether the agent is only repeating the message it was just sent. */
function echoes(messages: ChatMessage[], text: string) {
  const last = messages.filter((message) => message.kind !== 'turn-start').at(-1)
  return last?.role === 'user' && last.text.trim() === text.trim()
}

type StoredMessage = { id: string; role: string; kind: string; text: string }

const knownKinds = new Set<ChatMessage['kind']>(['activity', 'thinking', 'tool', 'command', 'plan', 'error', 'turn-start', 'turn-end'])

/** Turns the saved transcript into chat items, joining streamed chunks of one reply. */
function fromStored(stored: StoredMessage[], nextID: () => number): ChatMessage[] {
  const out: ChatMessage[] = []
  for (const message of stored) {
    if (message.role === 'system' && message.kind !== 'permission' && message.kind !== 'error') continue
    const role: ChatMessage['role'] = message.kind === 'permission' ? 'permission' : message.role === 'user' ? 'user' : message.role === 'assistant' ? 'assistant' : 'system'
    const kind = knownKinds.has(message.kind as ChatMessage['kind']) ? (message.kind as ChatMessage['kind']) : 'text'
    const last = out[out.length - 1]
    if (last && role === 'assistant' && last.role === 'assistant' && last.kind === kind && (kind === 'text' || kind === 'thinking')) {
      last.text += message.text
      continue
    }
    if (!message.text.trim()) continue
    out.push({ id: nextID(), role, kind, text: message.text })
  }
  return out
}

function relayURL(hostId: string) {
  const scheme = window.location.protocol === 'https:' ? 'wss' : 'ws'
  return `${scheme}://${window.location.host}/api/v1/live/hosts/${encodeURIComponent(hostId)}/ws?client=web`
}

export function LiveSessionChat({
  draftKey,
  hostId,
  name,
  runtime,
  clients = 0,
  initialMessages = [],
  initialQueue = [],
  resuming = false,
  onResume,
  pickFiles,
  headerActions,
  onTurnEnd,
  isolated = false,
  addText,
}: {
  /** Keeps unsent text under this key while another conversation is shown. */
  draftKey?: string
  /** The running session; without one the transcript is shown read only. */
  hostId?: string
  name?: string
  runtime?: string
  clients?: number
  /** The saved transcript; read once on mount, so mount after it loads. */
  initialMessages?: StoredMessage[]
  /** Messages to send once the session is up, such as the one that resumed it. */
  initialQueue?: string[]
  resuming?: boolean
  /** Restarts a stopped session; `text` is the message that asked for it. */
  onResume?: (text?: string) => void
  /** Picks files from the system chooser, when the session runs on this computer. */
  pickFiles?: () => Promise<string[]>
  /** Buttons at the end of the header. */
  headerActions?: ReactNode
  /** The agent finished a turn, so its folder may have changed. */
  onTurnEnd?: () => void
  /** The sandbox sets what the agent may do, so its own modes are not offered. */
  isolated?: boolean
  /** Set to what adds text to the unsent message. */
  addText?: RefObject<((text: string) => void) | null>
}) {
  const { t } = useI18n()
  const [connected, setConnected] = useState(false)
  const [controller, setController] = useState(true)
  const [leaseOwner, setLeaseOwner] = useState('')
  const [error, setError] = useState('')
  const [input, setInput] = useState(() => drafts.get(draftKey ?? '') ?? '')
  useEffect(() => {
    if (!draftKey) return
    if (input) drafts.set(draftKey, input)
    else drafts.delete(draftKey)
  }, [draftKey, input])
  useImperativeHandle(addText, () => (text: string) => {
    closeCompletion()
    setInput((current) => (current.trim() ? `${current.trimEnd()}\n\n${text}` : text))
    inputRef.current?.focus()
  }, [])
  const nextID = useRef(1)
  const [messages, setMessages] = useState<ChatMessage[]>(() => fromStored(initialMessages, () => nextID.current++))
  const [requests, setRequests] = useState<{ requestId: string; summary: string }[]>([])
  const permission = requests[0]
  const [working, setWorking] = useState(false)
  const shared = useDirectQueue(setInput)
  const [queue, setQueue] = useState<string[]>(initialQueue)
  const socket = useRef<WebSocket | null>(null)
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const [completion, setCompletion] = useState<Completion | null>(null)
  const [suggestions, setSuggestions] = useState<Suggestion[]>([])
  const [highlight, setHighlight] = useState(0)
  const requestID = useRef('')
  const requestTimer = useRef<number | undefined>(undefined)
  const [acp, setACP] = useState<ACPSetting[]>()
  const [acpError, setACPError] = useState(false)
  const [model, setModel] = useState('')
  const [models, setModels] = useState<ModelOption[]>([])
  const [permissionMode, setPermissionMode] = useState('')
  const [sandboxMode, setSandboxMode] = useState('')

  const turnEnded = useRef(onTurnEnd)
  turnEnded.current = onTurnEnd

  useEffect(() => {
    let cancelled = false
    let ws: WebSocket | null = null
    setConnected(false)
    shared.reset()
    setWorking(false)
    setController(true)
    setError('')
    setRequests([])
    setACP(undefined)
    setACPError(false)
    setModels([])
    setModel('')
    setPermissionMode('')
    setSandboxMode('')
    if (!hostId) return
    try {
      ws = new WebSocket(relayURL(hostId))
    } catch (nextError) {
      setError(nextError instanceof Error ? nextError.message : String(nextError))
      return
    }
    socket.current = ws
    ws.onopen = () => {
      if (!cancelled) setConnected(true)
    }
    ws.onclose = () => {
      if (!cancelled) { shared.lost(); setRequests([]); setConnected(false) }
    }
    ws.onerror = () => {
      if (!cancelled) setError(t('live.connectionFailed'))
    }
    ws.onmessage = (event) => {
      if (cancelled) return
      let msg: WireMessage
      try {
        msg = JSON.parse(String(event.data)) as WireMessage
      } catch {
        return
      }
      const dispatched = shared.receive(msg.type, msg.payload)
      if (dispatched) setMessages(prev => [...prev, { id: nextID.current++, role: 'user', kind: 'text', text: dispatched.text }])
      if (msg.type === 'acp-setting-error') {
        setACPError(true)
        return
      }
      if (msg.type === 'keepalive') {
        const next = configFrom(msg.payload)
        const settings = readACPSettings(msg.payload?.acp_settings)?.filter((setting) => !isolated || !isMode(setting))
        if (settings) {
          setACP(settings)
          setACPError(false)
          setModel(next.model ?? '')
          setModels(next.models ?? [])
        } else {
          if (next.model) setModel(next.model)
          if (next.models?.length) setModels(next.models)
        }
        if (next.permissionMode) setPermissionMode(next.permissionMode)
        if (next.sandboxMode) setSandboxMode(next.sandboxMode)
        return
      }
      if (msg.type === 'list-commands-response' || msg.type === 'list-dir-response') {
        const payload = (msg.payload ?? {}) as Record<string, any>
        if (payload.request_id !== requestID.current) return
        const items: Suggestion[] =
          msg.type === 'list-commands-response'
            ? ((payload.commands ?? []) as { name: string; summary?: string; argument_hint?: string }[]).map((command) => ({
                value: `/${command.name}`,
                label: `/${command.name}`,
                hint: [command.argument_hint, command.summary].filter(Boolean).join(' · '),
              }))
            : ((payload.entries ?? []) as { name: string; display_path?: string }[]).map((entry) => ({
                value: `@${entry.display_path || entry.name}`,
                label: entry.display_path || entry.name,
              }))
        setSuggestions(items)
        setHighlight(0)
        return
      }
      if (msg.type === 'control' && (msg.payload as { action?: string } | undefined)?.action === 'turn') {
        setWorking(true) // it began before this page attached
        return
      }
      if (msg.type === 'turn-start') {
        setWorking(true)
        setMessages((prev) => [...prev, { id: nextID.current++, role: 'system', kind: 'turn-start', text: '' }])
        return
      }
      if (msg.type === 'turn-end') {
        setRequests([])
        setWorking(false)
        turnEnded.current?.()
        return
      }
      if (msg.type === 'activity') {
        const item: ChatMessage = { id: nextID.current++, role: 'assistant', kind: 'activity', text: JSON.stringify(msg.payload ?? {}) }
        setMessages(prev => mergeActivity(prev, item))
        return
      }
      if (msg.type === 'text') {
        const decoded = decodeText(msg.payload)
        if (!decoded) return
        setMessages((prev) => {
          if (decoded.append && prev.length > 0) {
            const last = prev[prev.length - 1]
            if (last.role === 'assistant' && last.kind === decoded.kind) {
              return [...prev.slice(0, -1), { ...last, text: last.text + decoded.text }]
            }
          }
          // Blank text matters only inside a reply.
          if (!decoded.text.trim()) return prev
          if (decoded.role === 'user' && echoes(prev, decoded.text)) return prev
          return [...prev, { id: nextID.current++, role: decoded.role, kind: decoded.kind, text: decoded.text }]
        })
        return
      }
      if (msg.type === 'permission-cleared' || msg.type === 'permission-response') {
        const id = msg.payload?.request_id
        setRequests(list => list.filter(item => item.requestId !== id))
        return
      }
      if (msg.type === 'permission-request') {
        const requestId = String(msg.payload?.request_id ?? '')
        const summary = String(msg.payload?.summary ?? msg.payload?.tool ?? t('live.permissionRequest'))
        if (requestId) setRequests(list => list.some(r => r.requestId === requestId) ? list : [...list, { requestId: requestId, summary }])
        setMessages((prev) => [
          ...prev,
          { id: nextID.current++, role: 'permission', kind: 'permission', text: summary, requestId },
        ])
        return
      }
      if (msg.type === 'control' && (msg.payload as { action?: string } | undefined)?.action === 'lease') {
        setController(Boolean((msg.payload as { controller?: boolean } | undefined)?.controller))
        setLeaseOwner(String((msg.payload as { owner?: string } | undefined)?.owner ?? ''))
        return
      }
      if (msg.type === 'error') {
        const text = String(msg.payload?.message ?? t('live.unknownError'))
        setMessages((prev) => [...prev, { id: nextID.current++, role: 'system', kind: 'error', text }])
      }
    }
    return () => {
      cancelled = true
      ws?.close()
      socket.current = null
    }
  }, [hostId, t])

  const send = () => {
    const text = input.trim()
    if (!hostId) {
      if (!text || resuming) return
      onResume?.(text)
      setInput('')
      return
    }
    if (!controller || !text || socket.current?.readyState !== WebSocket.OPEN) return
    if (!controller || !shared.ready) return
    if (shared.items) {
      shared.add(socket.current, text)
      closeCompletion()
      return
    }
    if (working) {
      setQueue((current) => [...current, text])
    } else {
      socket.current.send(JSON.stringify({ type: 'input', payload: { data: text } }))
    }
    setInput('')
    closeCompletion()
  }

  const closeCompletion = () => {
    window.clearTimeout(requestTimer.current)
    requestID.current = ''
    setCompletion(null)
    setSuggestions([])
  }

  // Asks the session what fits what is being typed; the agent's machine
  // answers, since the commands and files are there.
  const changeInput = (text: string) => {
    setInput(text)
    const caret = inputRef.current?.selectionStart ?? text.length
    const next = hostId && connected ? completionAt(text, caret) : null
    if (!next) {
      closeCompletion()
      return
    }
    setCompletion(next)
    window.clearTimeout(requestTimer.current)
    requestTimer.current = window.setTimeout(() => {
      if (socket.current?.readyState !== WebSocket.OPEN) return
      const id = `${next.kind}-${Date.now()}`
      requestID.current = id
      socket.current.send(
        JSON.stringify(
          next.kind === 'command'
            ? { type: 'list-commands', payload: { query: next.query, request_id: id } }
            : { type: 'list-dir', payload: { query: next.query, recursive: true, limit: 50, request_id: id } },
        ),
      )
    }, 120)
  }

  const pick = (suggestion: Suggestion) => {
    if (!completion) return
    const text = input.slice(0, completion.start) + suggestion.value + ' ' + input.slice(completion.end)
    const caret = completion.start + suggestion.value.length + 1
    setInput(text)
    closeCompletion()
    requestAnimationFrame(() => {
      inputRef.current?.focus()
      inputRef.current?.setSelectionRange(caret, caret)
    })
  }

  const completionKeys = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (!completion || suggestions.length === 0) return false
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      const step = event.key === 'ArrowDown' ? 1 : -1
      setHighlight((current) => (current + step + suggestions.length) % suggestions.length)
      return true
    }
    if (event.key === 'Enter' || event.key === 'Tab') {
      pick(suggestions[highlight] ?? suggestions[0])
      return true
    }
    if (event.key === 'Escape') {
      closeCompletion()
      return true
    }
    return false
  }

  // Picked files go in where the cursor is, as @-mentions with full paths.
  const attachFiles = async () => {
    if (!pickFiles) return
    const caret = inputRef.current?.selectionStart ?? input.length
    const paths = await pickFiles()
    if (paths.length === 0) return
    const mention = paths.map((path) => (/\s/.test(path) ? `@"${path}"` : `@${path}`)).join(' ')
    const before = input.slice(0, caret)
    const after = input.slice(caret)
    const text = `${before}${before && !/\s$/.test(before) ? ' ' : ''}${mention} ${after.replace(/^\s+/, '')}`
    setInput(text)
    closeCompletion()
    const end = text.length - after.replace(/^\s+/, '').length
    requestAnimationFrame(() => {
      inputRef.current?.focus()
      inputRef.current?.setSelectionRange(end, end)
    })
  }

  // Sends only the setting that changed; the keepalive that follows confirms it.
  const sendConfig = (payload: Record<string, unknown>) => {
    if (!controller || socket.current?.readyState !== WebSocket.OPEN) return false
    socket.current.send(JSON.stringify({ type: 'session-config', payload }))
    return true
  }
  const switchModel = (next: string) => {
    if (next !== model && sendConfig({ model: next, apply_model: true }) && !acp) setModel(next)
  }
  const switchPermission = (next: string) => {
    if (next !== permissionMode && sendConfig({ permission_mode: next })) setPermissionMode(next)
  }
  const switchSandbox = (next: string) => {
    if (next !== sandboxMode && sendConfig({ sandbox_mode: next })) setSandboxMode(next)
  }
  const modeLabel = (kind: 'permission' | 'sandbox', value: string) => {
    const key = `live.${kind}.${value}`
    const label = t(key)
    return label === key ? value : label
  }
  const permissionChoices = PERMISSION_MODES[runtime ?? ''] ?? [permissionMode]
  const [searching, setSearching] = useState(false)

  useEffect(() => {
    if (!shared.ready || working || !controller || !connected || queue.length === 0) return
    if (socket.current?.readyState !== WebSocket.OPEN) return
    if (shared.items) {
      // A resume draft still needs acknowledgement; do not flush it twice.
      setInput(queue[0])
      setQueue([])
      shared.add(socket.current, queue[0])
      return
    }
    const [next, ...rest] = queue
    setQueue(rest)
    socket.current.send(JSON.stringify({ type: 'input', payload: { data: next } }))
  }, [working, controller, connected, queue, shared.ready, shared.items])
  const interrupt = () => {
    if (socket.current?.readyState !== WebSocket.OPEN) return
    socket.current.send(JSON.stringify({ type: 'control', payload: { action: controller ? 'interrupt' : 'take' } }))
  }
  const respondPermission = (decision: 'approved' | 'denied') => {
    if (!controller || !permission || socket.current?.readyState !== WebSocket.OPEN) return
    socket.current.send(JSON.stringify({ type: 'permission-response', payload: { request_id: permission.requestId, decision } }))
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <ChatHeader
        live={connected}
        title={name || hostId || runtime}
        subtitle={<>{runtime || 'agent'} · {clients} {t('live.clients')}</>}
        status={<>
          {working && <span className="animate-pulse text-xs text-warn">{t('live.working')}</span>}
          {hostId && !connected && (
            <span className="flex items-center gap-1 text-xs text-warn">
              <WifiOff className="h-3 w-3" /> {t('live.offline')}
            </span>
          )}
        </>}
        actions={<>
          <SideToggle icon={Search} label={t('thread.search')} hideLabel={t('thread.hideSearch')} active={searching} onClick={() => setSearching(!searching)} />
          {headerActions}
        </>}
      />

      {error && <p className="border-b border-line px-3 py-1.5 text-sm text-err">{error}</p>}

      <LiveThread
        messages={messages}
        busy={working}
        empty={hostId ? t('live.empty') : t('live.noMessages')}
        approval={controller ? permission?.requestId : undefined}
        search={searching ? { onClose: () => setSearching(false) } : undefined}
        onApproval={(approved) => respondPermission(approved ? 'approved' : 'denied')}
      />

      {!controller && (
        <div className="flex items-center gap-2 border-t border-line bg-panel2/50 px-3 py-2 text-sm">
          <span className="flex-1 text-muted">
            {leaseOwner === 'mobile'
              ? t('live.mobileControls')
              : leaseOwner === 'terminal'
                ? t('live.terminalControls')
                : t('live.readOnly')}
          </span>
          <Button
            variant="primary"
            className="h-7"
            onClick={() =>
              socket.current?.readyState === WebSocket.OPEN &&
              socket.current.send(JSON.stringify({ type: 'control', payload: { action: 'take' } }))
            }
          >
            {t('work.take')}
          </Button>
        </div>
      )}

      {shared.notice && <div role="status" className="px-3 text-sm text-muted">{t(shared.notice)}</div>}
      {!!shared.items?.length && (
        <div className="max-h-36 overflow-auto border-t border-line px-3 py-1 text-sm">
          {shared.items.map(item => (
            <div key={item.id} className="flex items-center gap-2 py-1">
              <span className="text-muted">{t(labels[item.state])}</span>
              <span className="min-w-0 flex-1 truncate" title={item.text}>{item.text}</span>
              {connected && controller && item.state !== 'sending' && item.state !== 'running' && (
                <Button size="xs" variant="ghost" className="-my-1" onClick={() => shared.remove(socket.current, item)}>
                  {t(item.state === 'queued' ? 'common.cancel' : 'live.qSkip')}
                </Button>
              )}
            </div>
          ))}
        </div>
      )}
      {queue.length > 0 && (
        <div className="flex flex-wrap gap-1 border-t border-line px-3 pt-2">
          {queue.map((text, index) => (
            <span
              key={`${index}-${text}`}
              className="flex max-w-[280px] items-center gap-1 rounded border border-line bg-panel2/60 px-2 py-1 text-xs text-muted"
            >
              <span className="truncate">{text}</span>
              <Button
                size="icon-inline"
                variant="ghost"
                className="hover:text-err"
                onClick={() => setQueue((current) => current.filter((_, position) => position !== index))}
                title={t('common.cancel')}
                aria-label={t('common.cancel')}
              >
                <X className="h-3 w-3" />
              </Button>
            </span>
          ))}
        </div>
      )}

      {hostId && acpError && <p role="alert" className="px-3 py-1 text-sm text-err">{t('live.acpError')}</p>}
      {!hostId && (
        <div className="flex items-center gap-2 border-t border-line bg-panel2/50 px-3 py-2 text-sm">
          <span className="flex-1 text-muted">{resuming ? t('live.resuming') : t('live.stoppedHint')}</span>
          {onResume && (
            <Button variant="primary" className="h-7" disabled={resuming} onClick={() => onResume()}>
              <PlugZap className="h-3.5 w-3.5" /> {t('live.resume')}
            </Button>
          )}
        </div>
      )}

      <div className="border-t border-line p-3">
        <Composer
          value={input}
          onChange={changeInput}
          onSubmit={send}
          inputRef={inputRef}
          onKeyDown={completionKeys}
          canSend={(hostId ? connected && controller && shared.ready && shared.notice !== 'live.qSaving' : Boolean(onResume) && !resuming) && Boolean(input.trim())}
          placeholder={hostId ? t('live.inputHint') : t('live.inputPlaceholder')}
          sendTitle={working ? t('live.queue') : t('live.send')}
          // One button: stop while the agent works and nothing is typed,
          // otherwise send, which queues during a turn.
          stop={hostId && controller && working && !input.trim() ? { onClick: interrupt, title: t('live.interrupt') } : undefined}
          tools={
            // An agent may offer many settings; they scroll rather than push the chat away.
            <div className="flex max-h-24 min-w-0 flex-wrap items-center gap-1 overflow-y-auto">
            {pickFiles && (
              <Button
                size="icon"
                variant="ghost"
                type="button"
                onClick={() => void attachFiles()}
                title={t('live.attachFiles')}
                aria-label={t('live.attachFiles')}
              >
                <Paperclip className="h-3.5 w-3.5" />
              </Button>
            )}
            {hostId && models.length > 0 && (
              <Picker
                compact
                value={model}
                disabled={!connected || !controller}
                ariaLabel={t('live.model')}
                placeholder={t('live.defaultModel')}
                options={(model && !models.some((item) => item.id === model) ? [{ id: model }, ...models] : models).map((item) => ({ value: item.id, label: item.title || item.id }))}
                onChange={switchModel}
                className="max-w-[220px]"
              />
            )}
            {hostId && permissionMode && (
              <Picker
                compact
                value={permissionMode}
                disabled={!connected || !controller}
                ariaLabel={t('live.permissionMode')}
                options={permissionChoices.map((value) => ({ value, label: modeLabel('permission', value) }))}
                onChange={switchPermission}
                className="max-w-[180px]"
              />
            )}
            {hostId && sandboxMode && (
              <Picker
                compact
                value={sandboxMode}
                disabled={!connected || !controller}
                ariaLabel={t('live.sandboxMode')}
                options={SANDBOX_MODES.map((value) => ({ value, label: modeLabel('sandbox', value) }))}
                onChange={switchSandbox}
                className="max-w-[180px]"
              />
            )}
            {hostId && acp?.map((setting) => {
              const name = acpName(setting, t)
              const Icon = acpIcon(setting)
              const label = (value: string) => acpLabel(setting, value, t('live.acpOn'), t('live.acpOff'))
              const choose = (value: string) => {
                if (value !== setting.current && sendConfig(acpSelection(setting, value))) setACPError(false)
              }
              const detail = setting.options.find((choice) => choice.id === setting.current)?.detail
              const title = [`${name}: ${label(setting.current)}`, detail, setting.description].filter(Boolean).join('\n')
              // A switch is one icon that lights up when on.
              if (setting.kind === 'boolean') {
                const on = setting.current === 'true'
                return (
                  <Button
                    size="icon"
                    variant="ghost"
                    className={cn(on && 'text-accent2 hover:text-accent2')}
                    key={`${setting.kind}:${setting.id}`}
                    type="button"
                    aria-label={name}
                    aria-pressed={on}
                    title={title}
                    disabled={!controller || !connected}
                    onClick={() => choose(on ? 'false' : 'true')}
                  >
                    <Icon className="h-3.5 w-3.5" />
                  </Button>
                )
              }
              return (
                <Picker
                  key={`${setting.kind}:${setting.id}`}
                  compact
                  leading={<Icon className="h-3.5 w-3.5 shrink-0" />}
                  className="max-w-[160px]"
                  ariaLabel={name}
                  title={title}
                  disabled={!controller || !connected}
                  value={setting.current}
                  placeholder={setting.current}
                  options={setting.options.map((choice) => ({ value: choice.id, hint: choice.detail, label: label(choice.id) }))}
                  onChange={choose}
                />
              )
            })}
            </div>
          }
          popup={
            completion && suggestions.length > 0 ? (
              <div
                role="listbox"
                className="absolute bottom-full left-0 right-0 z-30 mb-1 max-h-64 overflow-y-auto rounded-md border border-line2 bg-panel py-1 shadow-lg"
              >
                {suggestions.map((suggestion, index) => (
                  <button
                    key={suggestion.value}
                    type="button"
                    role="option"
                    aria-selected={index === highlight}
                    onMouseDown={(event) => event.preventDefault()}
                    onMouseEnter={() => setHighlight(index)}
                    onClick={() => pick(suggestion)}
                    className={cn(
                      'flex w-full items-center gap-2 px-2.5 py-1.5 text-left text-sm',
                      index === highlight ? 'bg-panel2 text-fg' : 'text-fg/90',
                    )}
                  >
                    {completion.kind === 'command' ? (
                      <SquareSlash className="h-3.5 w-3.5 shrink-0 text-muted" />
                    ) : (
                      <FileText className="h-3.5 w-3.5 shrink-0 text-muted" />
                    )}
                    <span className="shrink-0 font-mono">{suggestion.label}</span>
                    {suggestion.hint && <span className="truncate text-xs text-muted">{suggestion.hint}</span>}
                  </button>
                ))}
              </div>
            ) : undefined
          }
        />
      </div>
    </div>
  )
}
