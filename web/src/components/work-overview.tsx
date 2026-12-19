import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import type { AttentionItem, WorkState } from '../lib/api'
import { age } from '../lib/utils'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'

export function workPath(kind: WorkState['kind'], id: string) {
  return `/conversations?${kind}=${encodeURIComponent(id)}`
}

const enabledKey = 'direct.systemAlerts'
export function WorkOverview({ work }: { work: WorkState[] }) {
  const { t } = useI18n()
  const { setWorkspaceId } = useWorkspace()
  const navigate = useNavigate()
  const supported = typeof Notification !== 'undefined'
  const [enabled, setEnabled] = useState(() => supported && Notification.permission === 'granted' && localStorage.getItem(enabledKey) === '1')
  async function toggle() {
    const next = !enabled && await Notification.requestPermission() === 'granted'
    localStorage.setItem(enabledKey, next ? '1' : '0')
    setEnabled(next)
  }
  return <section className="mt-4 text-xs">
    <h3 className="flex items-center justify-between font-medium">{t('work.title')} · {work.length}
      {supported && <label><input type="checkbox" checked={enabled} onChange={() => void toggle()} /> {t('work.alerts')}</label>}
    </h3>
    {work.map((w, i) => {
      const prev = work[i-1]
      const group = !prev || prev.machineId !== w.machineId || prev.folder !== w.folder || prev.workspaceId !== w.workspaceId
      return <div key={`${w.kind}:${w.id}`}>
        {group && <div className="mt-3 break-all text-muted">{w.workspaceId} · {w.machineId} · {w.folder}</div>}
        <button className="flex w-full items-center gap-3 border-b border-line py-2 text-left hover:bg-panel2" onClick={() => {
          setWorkspaceId(w.workspaceId)
          navigate(workPath(w.kind, w.id))
        }}>
          <span className="min-w-0 flex-1 truncate">{w.title || w.id}</span>
          {!w.online && <span className="text-muted">{t('work.offline')}</span>}
          {w.stale && <span className="text-warn">{t('work.stale')}</span>}
          <span>{t(`work.${w.state}`)}</span>
          <span className="text-muted">{w.source} · {age(w.updatedAt)}</span>
        </button>
      </div>
    })}
  </section>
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
