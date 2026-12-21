import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import type { AttentionItem, WorkState } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'

export function workPath(kind: WorkState['kind'], id: string) {
  return `/conversations?${kind}=${encodeURIComponent(id)}`
}

const enabledKey = 'direct.systemAlerts'

/** SystemAlertsToggle turns on OS notifications for work that needs the person. */
export function SystemAlertsToggle() {
  const { t } = useI18n()
  const supported = typeof Notification !== 'undefined'
  const [enabled, setEnabled] = useState(() => supported && Notification.permission === 'granted' && localStorage.getItem(enabledKey) === '1')
  async function toggle() {
    const next = !enabled && await Notification.requestPermission() === 'granted'
    localStorage.setItem(enabledKey, next ? '1' : '0')
    setEnabled(next)
  }
  if (!supported) return null
  return <label className="flex items-center gap-1.5 text-[12px] text-muted">
    <input type="checkbox" checked={enabled} onChange={() => void toggle()} /> {t('work.alerts')}
  </label>
}

// Never alert on initial hydration, or include machine-provided text on the lock screen.
export function useWorkAlerts(items?: AttentionItem[]) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const { setWorkspaceId } = useWorkspace()
  const previous = useRef<Set<string> | null>(null)
  const active = useRef(new Map<string, Notification>())
  useEffect(() => {
    const alerts = active.current
    return () => { alerts.forEach(n => n.close()); alerts.clear() }
  }, [])
  useEffect(() => {
    if (!items || typeof Notification === 'undefined') return
    const next = new Set<string>()
    const enabled = Notification.permission === 'granted' && localStorage.getItem(enabledKey) === '1'
    for (const item of items) {
      const id = `${item.workspaceId}:${item.reason}:${item.ref}`
      next.add(id)
      if (!enabled || !previous.current || previous.current.has(id) || document.visibilityState === 'visible' || item.reason === 'interrupted') continue
      try {
        const n = new Notification(t('nav.needsYou'), { body: t(`attention.${item.reason}`), tag: id })
        n.onclick = () => {
          window.focus()
          setWorkspaceId(item.workspaceId)
          const target = item.conversationId ? workPath('conversation', item.conversationId)
            : item.terminalId ? workPath('terminal', item.terminalId)
            : item.taskId ? `/tasks/${encodeURIComponent(item.taskId)}`
            : item.runId ? `/runs/${encodeURIComponent(item.runId)}`
            : item.sessionId ? `/sessions/${encodeURIComponent(item.sessionId)}` : '/runs?scope=all&filter=attention'
          navigate(target)
          n.close()
        }
        active.current.set(id, n)
      } catch { /* Some embedded views expose Notification but only support in-app badges. */ }
    }
    active.current.forEach((n, id) => {
      if (!enabled || !next.has(id)) { n.close(); active.current.delete(id) }
    })
    previous.current = next
  }, [items, navigate, setWorkspaceId, t])
}
