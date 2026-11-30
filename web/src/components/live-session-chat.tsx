import { useEffect, useRef, useState } from 'react'
import { PlugZap, Send, ShieldQuestion, Square, WifiOff } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'
import { TranscriptBlocks } from './transcript'

type ChatMessage = {
  id: number
  role: 'user' | 'assistant' | 'system' | 'permission'
  kind: 'text' | 'thinking' | 'tool' | 'command' | 'permission' | 'plan' | 'turn-start' | 'turn-end'
  text: string
  requestId?: string
}

type WireMessage = {
  type: string
  payload?: Record<string, unknown>
}

type Decoded = { role: ChatMessage['role']; kind: ChatMessage['kind']; text: string; append: boolean }

function decodeText(payload: Record<string, unknown> | undefined): Decoded | null {
  if (!payload) return null
  if (typeof payload.data === 'string') {
    const raw = payload.data
    const thinking = Boolean(payload.thinking)
    try {
      const event = JSON.parse(raw) as Record<string, any>
      if (event.type === 'user' && event.message?.content) {
        const text = String(event.message.content)
        return { role: 'user', kind: text.trimStart().startsWith('/') ? 'command' : 'text', text, append: false }
      }
      if (event.type === 'assistant' && Array.isArray(event.message?.content)) {
        return {
          role: 'assistant',
          kind: thinking ? 'thinking' : 'text',
          text: event.message.content.map((part: any) => String(part?.text ?? '')).join(''),
          append: true,
        }
      }
      if (event.type === 'content_block_delta' && event.delta?.text) {
        return { role: 'assistant', kind: thinking ? 'thinking' : 'text', text: String(event.delta.text), append: true }
      }
      if (event.type === 'system' && event.content) {
        return { role: 'system', kind: 'text', text: String(event.content), append: false }
      }
      return null
    } catch {
      // ACP adapters send plain text chunks. Tool/command markers are
      // normalized by the live host.
      if (raw.trimStart().startsWith('[tool] ')) {
        return { role: 'assistant', kind: 'tool', text: raw.trimStart().slice(7), append: false }
      }
      return { role: 'assistant', kind: thinking ? 'thinking' : 'text', text: raw, append: true }
    }
  }
  if (typeof payload.text === 'string') return { role: 'assistant', kind: 'text', text: payload.text, append: true }
  if (typeof payload.content === 'string') return { role: 'assistant', kind: 'text', text: payload.content, append: true }
  return null
}

function relayURL(hostId: string) {
  const scheme = window.location.protocol === 'https:' ? 'wss' : 'ws'
  return `${scheme}://${window.location.host}/api/v1/live/hosts/${encodeURIComponent(hostId)}/ws?client=web`
}

export function LiveSessionChat({
  hostId,
  name,
  runtime,
  clients = 0,
  initialMessages = [],
}: {
  hostId: string
  name?: string
  runtime?: string
  clients?: number
  initialMessages?: { id: string; role: string; kind: string; text: string }[]
}) {
  const { t } = useI18n()
  const [connected, setConnected] = useState(false)
  const [controller, setController] = useState(true)
  const [leaseOwner, setLeaseOwner] = useState('')
  const [error, setError] = useState('')
  const [input, setInput] = useState('')
  const [messages, setMessages] = useState<ChatMessage[]>(() =>
    initialMessages
      .filter((message) => message.role !== 'system' || message.kind === 'permission')
      .map((message) => ({
        id: nextID.current++,
        role: message.role === 'user' ? 'user' : message.role === 'assistant' ? 'assistant' : 'system',
        kind:
          message.kind === 'thinking' ||
          message.kind === 'tool' ||
          message.kind === 'command' ||
          message.kind === 'plan' ||
          message.kind === 'turn-start' ||
          message.kind === 'turn-end'
            ? (message.kind as ChatMessage['kind'])
            : 'text',
        text: message.text,
      })),
  )
  const [pendingPermission, setPendingPermission] = useState<string | null>(null)
  const [working, setWorking] = useState(false)
  const [queue, setQueue] = useState<string[]>([])
  const socket = useRef<WebSocket | null>(null)
  const nextID = useRef(1)
  const listRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    listRef.current?.scrollTo({ top: listRef.current.scrollHeight })
  }, [messages])

  useEffect(() => {
    let cancelled = false
    let ws: WebSocket | null = null
    setConnected(false)
    setController(true)
    setError('')
    setMessages([])
    setPendingPermission(null)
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
      if (!cancelled) setConnected(false)
    }
    ws.onerror = () => {
      if (!cancelled) setError(t('live.connectionFailed'))
    }
    ws.onmessage = (event) => {
      let msg: WireMessage
      try {
        msg = JSON.parse(String(event.data)) as WireMessage
      } catch {
        return
      }
      if (msg.type === 'turn-start') {
        setWorking(true)
        setMessages((prev) => [...prev, { id: nextID.current++, role: 'system', kind: 'turn-start', text: '' }])
        return
      }
      if (msg.type === 'turn-end') {
        setWorking(false)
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
          return [...prev, { id: nextID.current++, role: decoded.role, kind: decoded.kind, text: decoded.text }]
        })
        return
      }
      if (msg.type === 'permission-request') {
        const requestId = String(msg.payload?.request_id ?? '')
        const summary = String(msg.payload?.summary ?? msg.payload?.tool ?? t('live.permissionRequest'))
        setPendingPermission(requestId)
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
        setError(String(msg.payload?.message ?? t('live.unknownError')))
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
    if (!controller || !text || socket.current?.readyState !== WebSocket.OPEN) return
    if (working) {
      setQueue((current) => [...current, text])
    } else {
      socket.current.send(JSON.stringify({ type: 'input', payload: { data: text } }))
    }
    setInput('')
  }

  useEffect(() => {
    if (working || !controller || !connected || queue.length === 0) return
    if (socket.current?.readyState !== WebSocket.OPEN) return
    const [next, ...rest] = queue
    setQueue(rest)
    socket.current.send(JSON.stringify({ type: 'input', payload: { data: next } }))
  }, [working, controller, connected, queue])
  const interrupt = () => {
    if (socket.current?.readyState !== WebSocket.OPEN) return
    socket.current.send(JSON.stringify({ type: 'control', payload: { action: controller ? 'interrupt' : 'takeover' } }))
  }
  const respondPermission = (decision: 'approved' | 'denied') => {
    if (!pendingPermission || socket.current?.readyState !== WebSocket.OPEN) return
    socket.current.send(JSON.stringify({ type: 'permission-response', payload: { request_id: pendingPermission, decision } }))
    setPendingPermission(null)
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-11 shrink-0 items-center gap-2 border-b border-line px-3">
        <span className={`h-1.5 w-1.5 rounded-full ${connected ? 'bg-ok' : 'bg-muted/40'}`} />
        <div className="min-w-0 flex-1">
          <div className="truncate text-[13px] font-medium">{name || hostId}</div>
          <div className="truncate text-[10.5px] text-muted">
            {runtime || 'agent'} · {clients} {t('live.clients')}
          </div>
        </div>
        {working && (
          <span className="animate-pulse text-[10px] text-warn">{t('live.working')}</span>
        )}
        {!connected && (
          <span className="flex items-center gap-1 text-[10.5px] text-warn">
            <WifiOff className="h-3 w-3" /> {t('live.offline')}
          </span>
        )}
      </div>

      {error && <p className="border-b border-line px-3 py-1.5 text-[11.5px] text-err">{error}</p>}

      <div ref={listRef} className="min-h-0 flex-1 overflow-y-auto p-4">
        <TranscriptBlocks
          empty={t('live.empty')}
          messages={messages.map((message) => ({
            id: String(message.id),
            role: message.role,
            kind: message.kind,
            text: message.text,
          }))}
        />
      </div>

      {!controller && (
        <div className="flex items-center gap-2 border-t border-line bg-panel2/50 px-3 py-2 text-[11.5px]">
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
              socket.current.send(JSON.stringify({ type: 'control', payload: { action: 'takeover' } }))
            }
          >
            {t('live.takeover')}
          </Button>
        </div>
      )}

      {pendingPermission && (
        <div className="flex items-center gap-2 border-t border-warn/30 bg-warn/10 px-3 py-2 text-[12px]">
          <ShieldQuestion className="h-4 w-4 text-warn" />
          <span className="flex-1">{t('live.permissionPrompt')}</span>
          <Button variant="primary" className="h-7" onClick={() => respondPermission('approved')}>
            {t('live.approve')}
          </Button>
          <Button variant="ghost" className="h-7" onClick={() => respondPermission('denied')}>
            {t('live.deny')}
          </Button>
        </div>
      )}

      {queue.length > 0 && (
        <div className="flex flex-wrap gap-1 border-t border-line px-3 pt-2">
          {queue.map((text, index) => (
            <span
              key={`${index}-${text}`}
              className="flex max-w-[280px] items-center gap-1 rounded border border-line bg-panel2/60 px-2 py-1 text-[10.5px] text-muted"
            >
              <span className="truncate">{text}</span>
              <button
                onClick={() => setQueue((current) => current.filter((_, position) => position !== index))}
                className="text-muted/60 hover:text-err"
                title={t('common.cancel')}
              >
                ×
              </button>
            </span>
          ))}
        </div>
      )}

      <div className="flex items-end gap-2 border-t border-line p-3">
        <textarea
          className="min-h-10 flex-1 resize-none rounded-md border border-line bg-panel px-3 py-2 text-[13px] outline-none focus:border-accent2"
          rows={2}
          value={input}
          onChange={(event) => setInput(event.target.value)}
          placeholder={t('live.inputPlaceholder')}
          onKeyDown={(event) => {
            if (event.key === 'Enter' && !event.shiftKey) {
              event.preventDefault()
              send()
            }
          }}
        />
        <Button variant="ghost" onClick={interrupt} title={t('live.interrupt')} className="h-10">
          <Square className="h-4 w-4" />
        </Button>
        <Button variant="primary" onClick={send} disabled={!connected || !controller || !input.trim()} className="h-10">
          <Send className="h-4 w-4" /> {t('live.send')}
        </Button>
      </div>
    </div>
  )
}
