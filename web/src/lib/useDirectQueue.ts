import { useRef, useState, type Dispatch, type SetStateAction } from 'react'

export const labels = {
  queued: 'live.queued', sending: 'live.qSending', running: 'live.qRunning',
  failed: 'live.qFailed', uncertain: 'live.qUncertain',
} as const

type Item = { id: string; text: string; state: keyof typeof labels }

export function useDirectQueue(setInput: Dispatch<SetStateAction<string>>) {
  const [items, setItems] = useState<Item[]>()
  const [ready, setReady] = useState(false)
  const [notice, setNotice] = useState<'live.qSaving' | 'live.qCheck'>()
  const pending = useRef<{ id: string; text: string } | null>(null)

  function lost() {
    if (pending.current) setNotice('live.qCheck')
    pending.current = null
  }

  function reset() {
    lost()
    setReady(false)
    setItems(undefined)
  }

  // The initial snapshot precedes the lease. No snapshot means an older
  // plane: never send an unsupported mutation or replay unconfirmed text.
  function receive(type: string, payload?: Record<string, unknown>) {
    if (type === 'control' && payload?.action === 'lease') setReady(true)
    if (type === 'error' && payload?.code === 'E_QUEUE') lost()
    if (type !== 'direct-queue' || !Array.isArray(payload?.items)) return
    const list = payload.items as Item[]
    if (!list.every(i => i && typeof i.id === 'string' && typeof i.text === 'string' &&
      Object.prototype.hasOwnProperty.call(labels, i.state))) return
    setItems(list)
    const request = pending.current
    if (request && payload.ack === request.id) {
      pending.current = null
      setNotice(undefined)
      setInput(current => current.trim() === request.text ? '' : current)
    }
    return list.find(item => item.id === payload.dispatch)
  }

  function add(socket: WebSocket, text: string) {
    if (pending.current || !ready) return
    const id = `${Date.now()}-${Math.random().toString(36).slice(2)}`
    pending.current = { id, text }
    setNotice('live.qSaving')
    socket.send(JSON.stringify({ type: 'control', payload: { action: 'queue', operation: 'add', id, text } }))
  }

  function remove(socket: WebSocket | null, item: Item) {
    if (socket?.readyState !== WebSocket.OPEN) return
    const operation = item.state === 'queued' ? 'cancel' : 'dismiss'
    socket.send(JSON.stringify({ type: 'control', payload: { action: 'queue', operation, id: item.id, state: item.state } }))
  }

  return { items, ready, notice, reset, lost, receive, add, remove }
}
