import { useEffect, useRef, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Loader2, Power, RotateCw } from 'lucide-react'
import { Terminal as XTerm } from '@xterm/xterm'
import '@xterm/xterm/css/xterm.css'
import { api, type ProgramStatus, type TerminalSession } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'

/**
 * A shell on an execution machine: an agent session's (opened where the
 * session ran, in its worktree) or a machine's own.
 */
export function TerminalPanel({
  workspaceId,
  agentSessionId,
  machineId,
  initialInput,
}: {
  workspaceId: string
  agentSessionId?: string
  machineId?: string
  /** Typed into the shell once it is up, without Enter: the user runs it. */
  initialInput?: string
}) {
  const { t } = useI18n()
  const target = { workspaceId, agentSessionId, machineId, cols: 120, rows: 32 }
  const [terminal, setTerminal] = useState<TerminalSession | null>(null)
  const [error, setError] = useState('')
  const [hasOutput, setHasOutput] = useState(false)
  const lastSeq = useRef(0)
  const created = useRef(false)
  const hostRef = useRef<HTMLDivElement>(null)
  const termRef = useRef<XTerm | null>(null)
  const inputRef = useRef<(data: string) => void>(() => {})
  const sendQueue = useRef<Promise<unknown>>(Promise.resolve())
  const previousTerminalID = useRef('')

  const { data: list } = useQuery({
    queryKey: ['terminal-sessions', workspaceId],
    queryFn: () => api.listTerminalSessions(workspaceId),
    refetchInterval: 5000,
  })

  useEffect(() => {
    if (terminal || created.current || !list) return
    const existing = list.items.find(
      (x) =>
        x.status !== 'exited' &&
        x.status !== 'closed' &&
        (agentSessionId ? x.agentSessionId === agentSessionId : !x.agentSessionId && x.machineId === machineId),
    )
    if (existing) {
      setTerminal(existing)
      return
    }
    created.current = true
    api
      .createTerminalSession(target)
      .then(setTerminal)
      .catch((e) => setError(String(e.message ?? e)))
    // target is rebuilt every render from these props.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [list, agentSessionId, machineId, workspaceId, terminal])

  useEffect(() => {
    const host = hostRef.current
    if (!host) return
    const term = new XTerm({
      cursorBlink: true,
      fontFamily: 'Consolas, "Cascadia Mono", monospace',
      fontSize: 12,
      lineHeight: 1.25,
      scrollback: 5000,
      theme: {
        background: '#0b0d10',
        foreground: '#d6e2ea',
        cursor: '#f4f4f5',
        selectionBackground: '#334155',
        black: '#0b0d10',
        brightBlack: '#64748b',
      },
    })
    term.open(host)
    term.resize(120, 32)
    termRef.current = term
    const disposable = term.onData((data) => inputRef.current(data))
    const parsed = term.onWriteParsed(() => term.refresh(0, term.rows - 1))
    term.focus()
    return () => {
      disposable.dispose()
      parsed.dispose()
      term.dispose()
      termRef.current = null
    }
  }, [])

  useEffect(() => {
    if (!terminal?.id) return
    if (previousTerminalID.current && previousTerminalID.current !== terminal.id) {
      lastSeq.current = 0
      setHasOutput(false)
      termRef.current?.reset()
    }
    previousTerminalID.current = terminal.id
  }, [terminal?.id])

  useEffect(() => {
    if (!terminal) return
    let stop = false
    const poll = async () => {
      try {
        const res = await api.terminalOutput(terminal.id, lastSeq.current)
        if (stop) return
        if (res.events.length > 0) {
          lastSeq.current = res.events[res.events.length - 1].seq
          const chunk = res.events.map((event) => event.data).join('')
          termRef.current?.write(chunk)
          setHasOutput(true)
        }
        setTerminal((prev) => (prev ? { ...prev, ...res.terminal } : res.terminal))
        // An ended shell produces nothing more.
        if (res.events.length === 0 && ['exited', 'closed'].includes(res.terminal.status)) {
          stop = true
          window.clearInterval(timer)
        }
      } catch (e) {
        if (!stop) setError(String((e as Error).message ?? e))
      }
    }
    void poll()
    const timer = window.setInterval(poll, 120)
    return () => {
      stop = true
      window.clearInterval(timer)
    }
  }, [terminal?.id])

  const ended = terminal?.status === 'exited' || terminal?.status === 'closed'
  const program = mainProgramStatus(terminal?.programStatus)

  // Finished and failed programs stay until someone has seen them; an open
  // panel is someone looking.
  const finishedAt = program && (program.state === 'done' || program.state === 'error') ? program.updatedAt : undefined
  useEffect(() => {
    if (!terminal || !finishedAt) return
    const timer = window.setTimeout(() => {
      if (document.visibilityState === 'visible') void api.seenTerminalStatus(terminal.id).catch(() => undefined)
    }, 3000)
    return () => window.clearTimeout(timer)
  }, [terminal?.id, finishedAt])
  const write = (data: string) => {
    if (!terminal || ended) return
    sendQueue.current = sendQueue.current
      .then(() => api.terminalInput(terminal.id, data))
      .catch((e) => setError(String((e as Error).message ?? e)))
  }
  inputRef.current = write

  // Wait for the prompt, so the command lands after the shell's own output.
  const typed = useRef('')
  useEffect(() => {
    if (!initialInput || !terminal || terminal.status !== 'running' || !hasOutput) return
    const key = `${terminal.id}:${initialInput}`
    if (typed.current === key) return
    typed.current = key
    write(initialInput)
    termRef.current?.focus()
    // write closes over the current terminal, which this effect tracks.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialInput, terminal?.id, terminal?.status, hasOutput])

  const close = useMutation({
    mutationFn: () => api.closeTerminalSession(terminal!.id),
    onSuccess: () => setTerminal((prev) => (prev ? { ...prev, status: 'closed' } : prev)),
  })
  const restart = useMutation({
    mutationFn: () => api.createTerminalSession(target),
    onSuccess: (t) => {
      lastSeq.current = 0
      setHasOutput(false)
      termRef.current?.reset()
      setTerminal(t)
    },
  })

  return (
    <div className="rounded-lg border border-line bg-[#0b0d10]">
      <div className="flex items-center gap-2 border-b border-line px-3 py-1.5">
        <span className="text-[11px] font-medium uppercase tracking-wider text-muted">{t('terminal.title')}</span>
        <span className="font-mono text-[10px] text-muted/60">{terminal?.id.slice(-10)}</span>
        <span className={`text-[10px] ${ended ? 'text-muted' : 'text-ok'}`}>{terminal?.status ?? 'starting'}</span>
        {program && <ProgramStatusBadge status={program} />}
        <div className="ml-auto flex gap-1">
          <Button size="sm" variant="ghost" onClick={() => restart.mutate()} disabled={restart.isPending}>
            <RotateCw className="h-3 w-3" /> {t('terminal.restart')}
          </Button>
          <Button size="sm" variant="ghost" onClick={() => close.mutate()} disabled={!terminal || ended || close.isPending}>
            <Power className="h-3 w-3" /> {t('terminal.close')}
          </Button>
        </div>
      </div>
      <div className="relative h-[560px] w-full overflow-hidden p-1">
        <div ref={hostRef} className="h-full w-full" onClick={() => termRef.current?.focus()} />
        {!hasOutput && !error && (
          <div className="pointer-events-none absolute inset-0 flex items-center justify-center gap-2 text-[12px] text-muted">
            {(terminal?.status === 'pending' || !terminal) && <Loader2 className="h-3 w-3 animate-spin" />}
            {t('terminal.waiting')}
          </div>
        )}
      </div>
      {error && <p className="border-t border-line px-3 py-1 text-[11px] text-err">{error}</p>}
      <p className="border-t border-line px-3 py-1 text-[10px] text-muted/60">
        {t('terminal.xtermHint')}
      </p>
    </div>
  )
}

const PROGRAM_RANK: Record<ProgramStatus['state'], number> = { blocked: 4, error: 3, working: 2, done: 1, idle: 0 }

/** The record that most needs a look: a wait, then a failure, work, a finish. */
function mainProgramStatus(records?: ProgramStatus[]): ProgramStatus | undefined {
  const shown = (records ?? []).filter((r) => r.state !== 'idle')
  return shown.sort((a, b) => PROGRAM_RANK[b.state] - PROGRAM_RANK[a.state])[0]
}

const PROGRAM_TONE: Record<ProgramStatus['state'], string> = {
  blocked: 'bg-warn/15 text-warn',
  error: 'bg-err/15 text-err',
  working: 'bg-info/15 text-info',
  done: 'bg-ok/15 text-ok',
  idle: 'text-muted',
}

function ProgramStatusBadge({ status }: { status: ProgramStatus }) {
  const { t } = useI18n()
  const label =
    status.state === 'blocked' && status.kind
      ? t(`terminal.program.${status.kind}`)
      : t(`terminal.program.${status.state as 'working' | 'blocked' | 'done' | 'error'}`)
  // msg and title come from the program: plain text only, never markup.
  const detail = status.msg || status.title
  return (
    <span
      className={`flex min-w-0 max-w-[50%] items-center gap-1 rounded px-1.5 py-0.5 text-[10px] ${PROGRAM_TONE[status.state]}`}
      title={detail}
    >
      {status.state === 'working' && <Loader2 className="h-3 w-3 shrink-0 animate-spin" />}
      <span className="shrink-0">
        {status.app ? `${status.app} · ` : ''}
        {label}
        {status.state === 'working' && status.progress !== undefined ? ` ${status.progress}%` : ''}
      </span>
      {detail && <span className="truncate opacity-80">{detail}</span>}
    </span>
  )
}
