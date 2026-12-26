import { useEffect, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { AlertTriangle, Loader2, Maximize2, SquarePen, X } from 'lucide-react'
import { api, type Agent, type AgentSession, type Machine, type SessionMessage } from '../lib/api'
import { ChatModel, ModelSelect } from './model-select'
import { waitText } from '../lib/wait'
import { useI18n } from '../lib/i18n'
import { errorMessage } from '../lib/errors'
import { isLocalHost } from '../lib/hosts'
import { cn } from '../lib/utils'
import { transcriptEntries, type TranscriptEntry } from '../lib/transcript'
import { ConversationScroll } from './conversation-scroll'
import { TranscriptBlocks } from './transcript'
import { Composer } from './composer'
import { sayInSession, takesMessages } from '../lib/run'
import { MachineSelect, RuntimeSelect } from './host-select'
import { Button } from './ui/button'

/** The role that gives an agent the plane's own tools (internal/assistant). */
export const ASSISTANT_ROLE = 'assistant'
/** The assistant's conversations live in the default workspace; its tools reach every workspace. */
export const ASSISTANT_WORKSPACE = 'ws_default'
const ACTIVE_RUN = new Set(['queued', 'leased', 'preparing', 'running', 'waiting_approval'])

export function isOnline(machine: Machine) {
  return machine.status === 'online' && Date.now() - new Date(machine.lastSeen).getTime() < 45000
}

/**
 * The global assistant: the plane's own agent, which gets the
 * plane's MCP tools, in one ongoing conversation opened from every page. Its
 * history and settings live on the assistant page; the panel opens it.
 */
export function AssistantPanel({ draft, onClose }: { draft?: { text: string }; onClose: () => void }) {
  const { t } = useI18n()
  const navigate = useNavigate()
  // The chat on screen, which the assistant page opens on.
  const [current, setCurrent] = useState('')
  // Bumped by the header's new-conversation button; the chat acts on it.
  const [newChat, setNewChat] = useState(0)
  const assistantQuery = useQuery({ queryKey: ['assistant'], queryFn: api.assistant })
  const machines = useQuery({ queryKey: ['machines'], queryFn: api.machines, refetchInterval: 15000 })
  const assistant = assistantQuery.data?.agent ?? undefined
  const online = (machines.data?.items ?? []).filter(isOnline)
  const runnable = assistant
    ? online.some((m) => (!assistant.machineId || m.id === assistant.machineId) && m.runtimes?.[assistant.backend])
    : false

  return (
    <aside className="flex w-[400px] shrink-0 flex-col border-l border-line bg-panel">
      <div className="flex h-11 shrink-0 items-center gap-2 border-b border-line px-3">
        <span className="text-base font-medium">{t('assistant.title')}</span>
        {assistant && (
          <span className="truncate font-mono text-xs text-muted">
            {assistant.backend}
            {assistant.machineId && ` @ ${online.find((m) => m.id === assistant.machineId)?.name ?? assistant.machineId}`}
          </span>
        )}
        <div className="ml-auto flex items-center gap-1">
          {assistant && (
            <Button size="icon-xs" variant="ghost" type="button" title={t('assistant.newChat')} aria-label={t('assistant.newChat')} onClick={() => setNewChat((n) => n + 1)}>
              <SquarePen className="h-3.5 w-3.5" />
            </Button>
          )}
          {assistant && (
            <Button
              size="icon-xs"
              variant="ghost"
              type="button"
              title={t('assistant.openPage')}
              aria-label={t('assistant.openPage')}
              onClick={() => {
                navigate(current ? `/assistant?session=${encodeURIComponent(current)}` : '/assistant')
                onClose()
              }}
            >
              <Maximize2 className="h-3.5 w-3.5" />
            </Button>
          )}
          <Button size="icon-xs" variant="ghost" type="button" title={t('assistant.close')} aria-label={t('assistant.close')} onClick={onClose}>
            <X className="h-3.5 w-3.5" />
          </Button>
        </div>
      </div>
      {assistantQuery.isLoading || machines.isLoading ? (
        <div className="flex flex-1 items-center justify-center text-muted">
          <Loader2 className="h-4 w-4 animate-spin" />
        </div>
      ) : !assistant ? (
        <AssistantSetup machines={online} onDone={() => undefined} />
      ) : (
        <>
          {!runnable && (
            <p className="flex items-start gap-1.5 border-b border-line bg-warn/10 px-3 py-2 text-xs leading-5 text-warn">
              <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              {t('assistant.unavailable', { runtime: assistant.backend })}
            </p>
          )}
          <AssistantChat agent={assistant} newChat={newChat} starter={draft} onCurrent={setCurrent} />
        </>
      )}
    </aside>
  )
}

/** Picks the runtime and machine the assistant runs on, from what is ready now. */
export function AssistantSetup({ current, machines, onDone }: { current?: Agent; machines: Machine[]; onDone: () => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  // The machine comes first; the runtimes offered are the ones it can run.
  // "Any machine" offers every runtime some online machine can run.
  const hosts = machines.filter((m) => Object.keys(m.runtimes ?? {}).length > 0)
  const runtimesOn = (id: string) => {
    const on = id ? hosts.filter((m) => m.id === id) : hosts
    return [...new Set(on.flatMap((m) => Object.keys(m.runtimes ?? {})))].sort()
  }
  // This computer first: the assistant then works even when other machines sleep.
  const local = hosts.find((m) => isLocalHost(m))
  const [machineId, setMachineId] = useState(
    current ? (current.machineId && hosts.some((m) => m.id === current.machineId) ? current.machineId : '') : (local?.id ?? ''),
  )
  const runtimes = runtimesOn(machineId)
  const [model, setModel] = useState(current?.model ?? '')
  const [runtime, setRuntime] = useState(
    current?.backend && runtimes.includes(current.backend) ? current.backend : (runtimes[0] ?? ''),
  )
  const pickRuntime = (id: string) => {
    setRuntime(id)
    setModel('') // models belong to their agent
  }
  const pickMachine = (id: string) => {
    setMachineId(id)
    const available = runtimesOn(id)
    if (!available.includes(runtime)) pickRuntime(available[0] ?? '')
  }

  const save = useMutation({
    mutationFn: async () => {
      // Only this endpoint makes an agent the assistant; its name is set once.
      return api.putAssistant({ name: current ? undefined : t('assistant.title'), backend: runtime, machineId, model: model.trim() })
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['assistant'] })
      onDone()
    },
  })

  return (
    <div className="flex flex-1 flex-col gap-3 overflow-y-auto p-4">
      <div>
        <h2 className="text-base font-medium">{t('assistant.setupTitle')}</h2>
        <p className="mt-1 text-sm leading-5 text-muted">{t('assistant.setupHint')}</p>
      </div>
      {hosts.length === 0 ? (
        <p className="text-sm text-warn">{t('assistant.noRuntime')}</p>
      ) : (
        <>
          <div className="text-sm text-muted">
            {t('assistant.machine')}
            <MachineSelect
              machines={hosts}
              value={machineId}
              onChange={pickMachine}
              anyLabel={t('assistant.anyMachine')}
              className="mt-1"
            />
          </div>
          <div className="text-sm text-muted">
            {t('assistant.runtime')}
            <RuntimeSelect
              runtimes={runtimes.map((id) => ({ id }))}
              machines={hosts}
              value={runtime}
              onChange={pickRuntime}
              className="mt-1"
            />
          </div>
          <div className="text-sm text-muted">
            {t('agents.model')}
            <ModelSelect machines={hosts} runtime={runtime} machineId={machineId} value={model} onChange={setModel} />
          </div>
          <p className="text-xs leading-5 text-muted">{t('assistant.signInHint')}</p>
          <div className="flex items-center justify-end gap-2">
            {save.error && <span className="mr-auto text-xs text-err">{errorMessage(save.error)}</span>}
            {current && (
              <Button size="sm" variant="ghost" type="button" onClick={onDone}>
                {t('assistant.cancel')}
              </Button>
            )}
            <Button
              size="sm"
              variant="primary"
              type="button"
              disabled={!runtime || save.isPending}
              onClick={() => save.mutate()}
            >
              {save.isPending && <Loader2 className="h-3 w-3 animate-spin" />}
              {current ? t('assistant.save') : t('assistant.start')}
            </Button>
          </div>
        </>
      )}
    </div>
  )
}

/**
 * A chat with the assistant. In the panel it is the newest open session of
 * the agent; on the assistant page sessionId picks one from the history, an
 * empty id starts a new one and onSession hears which session that became.
 */
export function AssistantChat({
  agent,
  newChat: newChatRequests = 0,
  starter,
  sessionId,
  onSession,
  onCurrent,
}: {
  agent: Agent
  newChat?: number
  /** The start of a message: a new object opens a new chat with it. */
  starter?: { text: string }
  sessionId?: string
  onSession?: (id: string) => void
  /** Hears the session on screen, or '' for a chat not started yet. */
  onCurrent?: (id: string) => void
}) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [draft, setDraft] = useState('')
  const [fresh, setFresh] = useState(false)
  // The run just sent, until the session reports it finished: it may sit
  // queued before the session's last run points at it.
  const [pendingRun, setPendingRun] = useState('')
  const sessions = useQuery({
    queryKey: ['assistant-sessions', agent.id],
    queryFn: () => api.sessions(ASSISTANT_WORKSPACE, undefined, undefined, agent.id),
  })
  const session: Pick<AgentSession, 'id'> | undefined =
    sessionId !== undefined
      ? sessionId
        ? { id: sessionId }
        : undefined
      : fresh
        ? undefined
        : [...(sessions.data?.sessions ?? [])]
            .filter((s) => s.status !== 'closed')
            .sort((a, b) => (b.updatedAt ?? '').localeCompare(a.updatedAt ?? ''))[0]
  useEffect(() => {
    onCurrent?.(session?.id ?? '')
  }, [session?.id, onCurrent])
  const detail = useQuery({
    queryKey: ['session', session?.id],
    queryFn: () => api.session(session!.id),
    enabled: !!session,
    refetchInterval: (q) => (ACTIVE_RUN.has(q.state.data?.session.lastRunStatus ?? '') || pendingRun ? 1500 : 8000),
  })
  const lastRunId = detail.data?.session.lastRunId ?? ''
  const lastRunStatus = detail.data?.session.lastRunStatus ?? ''
  const waiting = lastRunStatus === 'queued' ? detail.data?.session.waitingFor : undefined
  const running = ACTIVE_RUN.has(lastRunStatus) || (!!pendingRun && lastRunId !== pendingRun)
  useEffect(() => {
    if (pendingRun && lastRunId === pendingRun && !ACTIVE_RUN.has(lastRunStatus)) setPendingRun('')
  }, [pendingRun, lastRunId, lastRunStatus])
  const messages = useQuery({
    // Refetched when the last run changes or finishes, so its reply or error shows.
    queryKey: ['session-messages', session?.id, lastRunId, lastRunStatus],
    queryFn: () => api.sessionMessages(session!.id),
    enabled: !!session,
    refetchInterval: running ? 1500 : false,
  })

  // For a chat not started yet; one that is keeps its own.
  const [chosen, setChosen] = useState('')
  useEffect(() => setChosen(''), [session?.id])
  const machines = useQuery({ queryKey: ['machines'], queryFn: api.machines, refetchInterval: 15000 })
  const setModel = useMutation({
    mutationFn: async (model: string) => {
      if (session) await api.setSessionModel(session.id, model)
      else setChosen(model)
    },
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['session', session?.id] }),
  })

  const send = useMutation({
    mutationFn: async (prompt: string) => {
      let id = session?.id
      if (!id) {
        // Untitled: the plane names it after the first message.
        const created = await api.createSession({ workspaceId: ASSISTANT_WORKSPACE, agentId: agent.id, mode: 'chat', model: chosen || undefined })
        id = created.id
      }
      const run = await sayInSession(id, prompt, running ? { runId: lastRunId, status: lastRunStatus } : undefined)
      if (run) setPendingRun(run.id)
      return id
    },
    onSuccess: (id) => {
      setDraft('')
      setFresh(false)
      onSession?.(id)
      void qc.invalidateQueries({ queryKey: ['assistant-sessions', agent.id] })
      void qc.invalidateQueries({ queryKey: ['session', id] })
      void qc.invalidateQueries({ queryKey: ['session-messages', id] })
    },
  })
  const stop = useMutation({ mutationFn: () => api.stopSession(session!.id) })
  const newChat = useMutation({
    mutationFn: async () => {
      if (session) await api.closeSession(session.id)
    },
    onSuccess: () => {
      setFresh(true)
      setPendingRun('')
      setDraft('')
      void qc.invalidateQueries({ queryKey: ['assistant-sessions', agent.id] })
    },
  })
  const input = useRef<HTMLTextAreaElement>(null)
  useEffect(() => {
    if (!starter) return
    setFresh(true)
    setPendingRun('')
    setDraft(starter.text)
    input.current?.focus()
  }, [starter])
  // A request from the header; the initial count is not one.
  const handled = useRef(newChatRequests)
  useEffect(() => {
    if (newChatRequests === handled.current) return
    handled.current = newChatRequests
    if (running && session) void api.stopSession(session.id)
    newChat.mutate()
  }, [newChatRequests]) // eslint-disable-line react-hooks/exhaustive-deps

  const items = transcriptOf(messages.data?.messages ?? [])

  const submit = () => {
    const prompt = draft.trim()
    if (prompt && (!running || takesMessages(lastRunStatus)) && !send.isPending) send.mutate(prompt)
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <ConversationScroll key={session?.id ?? ''} className="px-3 py-3" sent={items.findLast((item) => item.role === 'user')?.id}>
        {items.length === 0 && !running && (
          <div className="space-y-2 pt-6 text-sm text-muted">
            <p>{t('assistant.empty')}</p>
            {['assistant.example1', 'assistant.example2', 'assistant.example3'].map((key) => (
              <button
                key={key}
                type="button"
                onClick={() => setDraft(t(key))}
                className="block w-full rounded-md border border-line2 px-2.5 py-1.5 text-left hover:text-fg"
              >
                {t(key)}
              </button>
            ))}
          </div>
        )}
        {items.length > 0 && <TranscriptBlocks messages={items} agentId={agent.id} agentName={agent.name} busy={running} />}
        {running && (
          <div className="mt-3 flex items-center gap-1.5 text-xs text-muted">
            <Loader2 className="h-3 w-3 animate-spin" /> {waiting ? waitText(t, waiting) : t('assistant.working')}
          </div>
        )}
      </ConversationScroll>
      <div className="shrink-0 border-t border-line p-2">
        {(send.error ?? setModel.error) && <p className="px-1 pb-1 text-xs text-err">{errorMessage(send.error ?? setModel.error)}</p>}
        <Composer
          inputRef={input}
          value={draft}
          onChange={setDraft}
          onSubmit={submit}
          canSend={Boolean(draft.trim())}
          sending={send.isPending}
          placeholder={t('assistant.placeholder')}
          sendTitle={t('assistant.send')}
          tools={
            <ChatModel
              machines={machines.data?.items ?? []}
              runtime={agent.backend}
              machineId={agent.machineId}
              value={(session ? detail.data?.session.model : chosen) || agent.model || ''}
              onChange={(model) => setModel.mutate(model)}
              disabled={setModel.isPending}
            />
          }
          stop={running && !(draft.trim() && takesMessages(lastRunStatus)) ? { onClick: () => stop.mutate(), title: t('assistant.stop') } : undefined}
        />
      </div>
    </div>
  )
}

/** The assistant's run messages without the run's own bookkeeping. */
function transcriptOf(messages: SessionMessage[]): TranscriptEntry[] {
  return transcriptEntries(messages).filter((entry) => entry.kind !== 'status' && entry.text.trim())
}
