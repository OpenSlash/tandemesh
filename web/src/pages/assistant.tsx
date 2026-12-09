import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { AlertTriangle, Loader2, Settings2, SquarePen } from 'lucide-react'
import { api } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Button } from '../components/ui/button'
import { ASSISTANT_ROLE, ASSISTANT_WORKSPACE, AssistantChat, AssistantSetup, isOnline } from '../components/assistant-panel'

/**
 * The assistant's own place: its chats on the left, kept apart from direct
 * conversations and other agents' sessions, and the chat picked on the right.
 */
export function AssistantPage() {
  const { t, lang } = useI18n()
  const [setup, setSetup] = useState(false)
  // '' is a new chat; it becomes the session the first message creates.
  // The panel opens this page on the chat it shows.
  const [params] = useSearchParams()
  const [selected, setSelected] = useState<string | null>(params.get('session'))
  // Bumped when the user picks a chat, not when a new one gets its id, so the
  // chat under way keeps its state.
  const [chatKey, setChatKey] = useState(0)
  const pick = (id: string) => {
    setSelected(id)
    setChatKey((key) => key + 1)
  }
  // Opened from the panel while already here: follow it to that chat.
  const asked = params.get('session')
  useEffect(() => {
    if (asked) pick(asked)
  }, [asked])
  const agents = useQuery({ queryKey: ['agents', 'assistant'], queryFn: () => api.agents('all', ASSISTANT_ROLE) })
  const machines = useQuery({ queryKey: ['machines'], queryFn: api.machines, refetchInterval: 15000 })
  const assistant = agents.data?.items.find((agent) => agent.role === ASSISTANT_ROLE)
  const online = (machines.data?.items ?? []).filter(isOnline)
  const runnable = assistant
    ? online.some((m) => (!assistant.machineId || m.id === assistant.machineId) && m.runtimes?.[assistant.backend])
    : false
  const sessions = useQuery({
    // The panel's key: a chat started in either shows in both.
    queryKey: ['assistant-sessions', assistant?.id],
    queryFn: () => api.sessions(ASSISTANT_WORKSPACE, undefined, undefined, assistant!.id),
    enabled: Boolean(assistant),
    refetchInterval: 10000,
  })
  const history = [...(sessions.data?.sessions ?? [])].sort((a, b) => (b.updatedAt ?? '').localeCompare(a.updatedAt ?? ''))
  const current = selected ?? history[0]?.id ?? ''
  const when = (iso?: string) =>
    iso ? new Date(iso).toLocaleString(lang === 'zh' ? 'zh-CN' : 'en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : ''

  if (agents.isLoading || machines.isLoading) {
    return (
      <div className="flex h-full items-center justify-center text-muted">
        <Loader2 className="h-4 w-4 animate-spin" />
      </div>
    )
  }
  if (!assistant || setup) {
    return (
      <div className="mx-auto flex h-full w-full max-w-md flex-col">
        <AssistantSetup current={assistant} machines={online} onDone={() => setSetup(false)} />
      </div>
    )
  }
  return (
    <div className="flex h-full min-h-0">
      <aside className="flex w-[300px] shrink-0 flex-col border-r border-line">
        <div className="flex items-start justify-between gap-2 px-4 pb-2 pt-4">
          <div className="min-w-0">
            <h1 className="text-[16px] font-semibold tracking-tight">{t('assistant.title')}</h1>
            <p className="mt-0.5 truncate font-mono text-[10.5px] text-muted">
              {assistant.backend}
              {assistant.machineId && ` @ ${online.find((m) => m.id === assistant.machineId)?.name ?? assistant.machineId}`}
            </p>
          </div>
          <div className="flex gap-1">
            <Button variant="ghost" className="h-7 px-2" title={t('assistant.settings')} onClick={() => setSetup(true)}>
              <Settings2 className="h-3.5 w-3.5" />
            </Button>
            <Button variant="primary" className="h-7" onClick={() => pick('')}>
              <SquarePen className="h-3.5 w-3.5" /> {t('assistant.newChat')}
            </Button>
          </div>
        </div>
        <div className="px-4 pb-1 pt-2 text-[10px] uppercase tracking-wider text-muted/70">{t('assistant.history')}</div>
        <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
          {history.length === 0 && <p className="px-2 py-3 text-[11.5px] text-muted">{t('assistant.noHistory')}</p>}
          {history.map((session) => (
            <button
              key={session.id}
              type="button"
              onClick={() => pick(session.id)}
              className={cn(
                'mb-0.5 flex w-full flex-col rounded-md px-2 py-2 text-left',
                current === session.id ? 'bg-panel2 text-fg' : 'text-muted hover:bg-panel2/50 hover:text-fg',
              )}
            >
              <span className="truncate text-[12px]">{session.title || t('assistant.newChat')}</span>
              <span className="mt-0.5 text-[10px] text-muted">{when(session.updatedAt)}</span>
            </button>
          ))}
        </div>
      </aside>
      <section className="flex min-w-0 flex-1 flex-col">
        {!runnable && (
          <p className="flex items-start gap-1.5 border-b border-line bg-warn/10 px-4 py-2 text-[11px] leading-5 text-warn">
            <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            {t('assistant.unavailable', { runtime: assistant.backend })}
          </p>
        )}
        <div className="mx-auto flex min-h-0 w-full max-w-3xl flex-1 flex-col">
          <AssistantChat key={chatKey} agent={assistant} sessionId={current} onSession={setSelected} />
        </div>
      </section>
    </div>
  )
}
