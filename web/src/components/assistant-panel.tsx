import { useEffect, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, Loader2, Send, Settings2, Square, SquarePen, Wrench, X } from 'lucide-react'
import { api, type Agent, type AgentSession, type Machine, type SessionMessage } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { errorMessage } from '../lib/errors'
import { isLocalHost } from '../lib/hosts'
import { cn } from '../lib/utils'
import { Markdown } from './markdown'

/** The role that gives an agent the plane's own tools (internal/assistant). */
const ASSISTANT_ROLE = 'assistant'
/** The assistant's conversations live in the default workspace; its tools reach every workspace. */
const ASSISTANT_WORKSPACE = 'ws_default'
const ACTIVE_RUN = new Set(['queued', 'leased', 'preparing', 'running', 'waiting_approval'])

function isOnline(machine: Machine) {
  return machine.status === 'online' && Date.now() - new Date(machine.lastSeen).getTime() < 45000
}

/**
 * The global assistant: an agent with the assistant role, which gets the
 * plane's MCP tools, in one ongoing conversation opened from every page.
 */
export function AssistantPanel({ onClose }: { onClose: () => void }) {
  const { t } = useI18n()
  const [setup, setSetup] = useState(false)
  // Bumped by the header's new-conversation button; the chat acts on it.
  const [newChat, setNewChat] = useState(0)
  const agents = useQuery({ queryKey: ['agents', 'all'], queryFn: () => api.agents('all') })
  const machines = useQuery({ queryKey: ['machines'], queryFn: api.machines, refetchInterval: 15000 })
  const assistant = agents.data?.items.find((agent) => agent.role === ASSISTANT_ROLE)
  const online = (machines.data?.items ?? []).filter(isOnline)
  const runnable = assistant
    ? online.some((m) => (!assistant.machineId || m.id === assistant.machineId) && m.runtimes?.[assistant.backend])
    : false

  return (
    <aside className="flex w-[400px] shrink-0 flex-col border-l border-line bg-panel">
      <div className="flex h-11 shrink-0 items-center gap-2 border-b border-line px-3">
        <span className="text-[13px] font-medium">{t('assistant.title')}</span>
        {assistant && (
          <span className="truncate font-mono text-[10.5px] text-muted">
            {assistant.backend}
            {assistant.machineId && ` @ ${online.find((m) => m.id === assistant.machineId)?.name ?? assistant.machineId}`}
          </span>
        )}
        <div className="ml-auto flex items-center gap-1">
          {assistant && !setup && (
            <button type="button" className="rounded p-1 text-muted hover:text-fg" title={t('assistant.newChat')} onClick={() => setNewChat((n) => n + 1)}>
              <SquarePen className="h-3.5 w-3.5" />
            </button>
          )}
          {assistant && (
            <button type="button" className="rounded p-1 text-muted hover:text-fg" title={t('assistant.settings')} onClick={() => setSetup(!setup)}>
              <Settings2 className="h-3.5 w-3.5" />
            </button>
          )}
          <button type="button" className="rounded p-1 text-muted hover:text-fg" title={t('assistant.close')} onClick={onClose}>
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>
      {agents.isLoading || machines.isLoading ? (
        <div className="flex flex-1 items-center justify-center text-muted">
          <Loader2 className="h-4 w-4 animate-spin" />
        </div>
      ) : !assistant || setup ? (
        <AssistantSetup current={assistant} machines={online} onDone={() => setSetup(false)} />
      ) : (
        <>
          {!runnable && (
            <p className="flex items-start gap-1.5 border-b border-line bg-warn/10 px-3 py-2 text-[11px] leading-5 text-warn">
              <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              {t('assistant.unavailable', { runtime: assistant.backend })}
            </p>
          )}
          <AssistantChat agent={assistant} newChat={newChat} />
        </>
      )}
    </aside>
  )
}

/** Picks the runtime and machine the assistant runs on, from what is ready now. */
function AssistantSetup({ current, machines, onDone }: { current?: Agent; machines: Machine[]; onDone: () => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { workspaces } = useWorkspace()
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
  const [runtime, setRuntime] = useState(
    current?.backend && runtimes.includes(current.backend) ? current.backend : (runtimes[0] ?? ''),
  )
  const pickMachine = (id: string) => {
    setMachineId(id)
    const available = runtimesOn(id)
    if (!available.includes(runtime)) setRuntime(available[0] ?? '')
  }

  const save = useMutation({
    mutationFn: async () => {
      const workspaceIds = workspaces.map((w) => w.id)
      if (current) {
        // The update replaces the agent and rejects read-only fields; send what it takes.
        return api.updateAgent(current.id, {
          name: current.name,
          instructions: current.instructions,
          model: current.model,
          skills: current.skills ?? [],
          repos: current.repos ?? [],
          tools: current.tools,
          backend: runtime,
          machineId,
          role: ASSISTANT_ROLE,
          workspaceIds: [...new Set([...(current.workspaceIds ?? []), ...workspaceIds])],
        })
      }
      return api.createAgent({
        name: t('assistant.title'),
        backend: runtime,
        model: '',
        skills: [],
        repos: [],
        role: ASSISTANT_ROLE,
        machineId,
        workspaceId: ASSISTANT_WORKSPACE,
        workspaceIds: workspaceIds.length ? workspaceIds : [ASSISTANT_WORKSPACE],
      })
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['agents'] })
      onDone()
    },
  })

  return (
    <div className="flex flex-1 flex-col gap-3 overflow-y-auto p-4">
      <div>
        <h2 className="text-[13px] font-medium">{t('assistant.setupTitle')}</h2>
        <p className="mt-1 text-[11.5px] leading-5 text-muted">{t('assistant.setupHint')}</p>
      </div>
      {hosts.length === 0 ? (
        <p className="text-[11.5px] text-warn">{t('assistant.noRuntime')}</p>
      ) : (
        <>
          <label className="text-[11.5px] text-muted">
            {t('assistant.machine')}
            <select
              value={machineId}
              onChange={(e) => pickMachine(e.target.value)}
              className="mt-1 h-8 w-full rounded-md border border-line2 bg-bg px-2 text-[12px] text-fg"
            >
              <option value="">{t('assistant.anyMachine')}</option>
              {hosts.map((m) => (
                <option key={m.id} value={m.id}>
                  {isLocalHost(m) ? t('acp.localHost', { name: m.name }) : m.name}
                </option>
              ))}
            </select>
          </label>
          <label className="text-[11.5px] text-muted">
            {t('assistant.runtime')}
            <select
              value={runtime}
              onChange={(e) => setRuntime(e.target.value)}
              className="mt-1 h-8 w-full rounded-md border border-line2 bg-bg px-2 text-[12px] text-fg"
            >
              {runtimes.map((id) => (
                <option key={id} value={id}>
                  {id}
                </option>
              ))}
            </select>
          </label>
          <p className="text-[11px] leading-5 text-muted">{t('assistant.signInHint')}</p>
          <div className="flex items-center justify-end gap-2">
            {save.error && <span className="mr-auto text-[11px] text-err">{errorMessage(save.error)}</span>}
            {current && (
              <button type="button" className="h-7 rounded-md px-3 text-[11.5px] text-muted hover:text-fg" onClick={onDone}>
                {t('assistant.cancel')}
              </button>
            )}
            <button
              type="button"
              disabled={!runtime || save.isPending}
              onClick={() => save.mutate()}
              className="inline-flex h-7 items-center gap-1.5 rounded-md bg-accent px-3 text-[11.5px] text-white disabled:opacity-50"
            >
              {save.isPending && <Loader2 className="h-3 w-3 animate-spin" />}
              {current ? t('assistant.save') : t('assistant.start')}
            </button>
          </div>
        </>
      )}
    </div>
  )
}

/** The assistant's ongoing conversation: the newest open session of the agent. */
function AssistantChat({ agent, newChat: newChatRequests }: { agent: Agent; newChat: number }) {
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
  const session: AgentSession | undefined = fresh
    ? undefined
    : [...(sessions.data?.sessions ?? [])]
        .filter((s) => s.status !== 'closed')
        .sort((a, b) => (b.updatedAt ?? '').localeCompare(a.updatedAt ?? ''))[0]
  const detail = useQuery({
    queryKey: ['session', session?.id],
    queryFn: () => api.session(session!.id),
    enabled: !!session,
    refetchInterval: (q) => (ACTIVE_RUN.has(q.state.data?.session.lastRunStatus ?? '') || pendingRun ? 1500 : 8000),
  })
  const lastRunId = detail.data?.session.lastRunId ?? ''
  const lastRunStatus = detail.data?.session.lastRunStatus ?? ''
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

  const send = useMutation({
    mutationFn: async (prompt: string) => {
      let id = session?.id
      if (!id) {
        const created = await api.createSession({ workspaceId: ASSISTANT_WORKSPACE, agentId: agent.id, mode: 'chat', title: t('assistant.title') })
        id = created.id
      }
      const run = await api.createSessionRun(id, { prompt })
      setPendingRun(run.id)
      return id
    },
    onSuccess: (id) => {
      setDraft('')
      setFresh(false)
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
  // A request from the header; the initial count is not one.
  const handled = useRef(newChatRequests)
  useEffect(() => {
    if (newChatRequests === handled.current) return
    handled.current = newChatRequests
    if (running && session) void api.stopSession(session.id)
    newChat.mutate()
  }, [newChatRequests]) // eslint-disable-line react-hooks/exhaustive-deps

  const items = (messages.data?.messages ?? []).filter((m) => m.kind !== 'result' && m.kind !== 'status' && m.text.trim())
  const endRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    // Braces matter: scrollIntoView returns a promise in current browsers,
    // and React would call whatever the effect returns as its cleanup.
    endRef.current?.scrollIntoView({ block: 'end' })
  }, [items.length, running])

  const submit = () => {
    const prompt = draft.trim()
    if (prompt && !running && !send.isPending) send.mutate(prompt)
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="min-h-0 flex-1 space-y-3 overflow-y-auto px-3 py-3">
        {items.length === 0 && !running && (
          <div className="space-y-2 pt-6 text-[11.5px] text-muted">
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
        {items.map((m, i) => (
          <ChatItem key={m.id ?? `${m.runId}-${i}`} message={m} />
        ))}
        {running && (
          <div className="flex items-center gap-1.5 text-[11px] text-muted">
            <Loader2 className="h-3 w-3 animate-spin" /> {t('assistant.working')}
          </div>
        )}
        <div ref={endRef} />
      </div>
      <div className="shrink-0 border-t border-line p-2">
        {send.error && <p className="px-1 pb-1 text-[11px] text-err">{errorMessage(send.error)}</p>}
        <div className="flex items-end gap-1.5">
          <textarea
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault()
                submit()
              }
            }}
            rows={2}
            placeholder={t('assistant.placeholder')}
            className="min-h-[52px] flex-1 resize-none rounded-md border border-line2 bg-bg px-2.5 py-2 text-[12px] text-fg outline-none focus:border-accent"
          />
          <div className="flex flex-col gap-1">
            {running ? (
              <button type="button" title={t('assistant.stop')} onClick={() => stop.mutate()} className="flex h-7 w-7 items-center justify-center rounded-md border border-line2 text-muted hover:text-fg">
                <Square className="h-3 w-3" />
              </button>
            ) : (
              <button type="button" title={t('assistant.send')} disabled={!draft.trim() || send.isPending} onClick={submit} className="flex h-7 w-7 items-center justify-center rounded-md bg-accent text-white disabled:opacity-40">
                {send.isPending ? <Loader2 className="h-3 w-3 animate-spin" /> : <Send className="h-3 w-3" />}
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  )
}

/** Tool calls show as one line with the tool's name; plane tools drop their prefix. */
function toolName(text: string) {
  const name = text.split(/\s/, 1)[0] ?? text
  return name.replace(/^mcp__tandemesh__/, '').replace(/^tandemesh[._/]/, '')
}

function ChatItem({ message }: { message: SessionMessage }) {
  const { t } = useI18n()
  if (message.role === 'user') {
    return (
      <div className="ml-8 whitespace-pre-wrap rounded-lg bg-accent/10 px-2.5 py-1.5 text-[12px] leading-5">{message.text}</div>
    )
  }
  if (message.kind === 'tool') {
    return (
      <div className="flex items-center gap-1.5 font-mono text-[10.5px] text-muted" title={message.text}>
        <Wrench className="h-3 w-3" />
        {toolName(message.text)}
      </div>
    )
  }
  if (message.kind === 'error') {
    return <div className="rounded-md bg-err/10 px-2.5 py-1.5 text-[11.5px] text-err">{message.text}</div>
  }
  if (message.kind === 'thought') {
    // The model's reasoning: there when wanted, out of the way of the answer.
    return (
      <details className="group text-[11px] text-muted">
        <summary className="cursor-pointer select-none list-none hover:text-fg">
          <span className="group-open:hidden">▸</span>
          <span className="hidden group-open:inline">▾</span> {t('assistant.thinking')}
        </summary>
        <div className="mt-1 whitespace-pre-wrap border-l border-line2 pl-2 leading-5">{message.text}</div>
      </details>
    )
  }
  return (
    <div className="text-[12px] leading-5">
      <Markdown>{message.text}</Markdown>
    </div>
  )
}
