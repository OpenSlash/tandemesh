import { SearchAddon } from '@xterm/addon-search'
import { useEffect, useImperativeHandle, useRef, useState, type ReactNode, type RefObject } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CaseSensitive, ChevronDown, ChevronUp, Keyboard, KeyboardOff, Loader2, Power, RotateCw, Search, X } from 'lucide-react'
import { Terminal as XTerm } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import { WebglAddon } from '@xterm/addon-webgl'
import '@xterm/xterm/css/xterm.css'
import { api, type ProgramStatus, type TerminalSession } from '../lib/api'
import { ApiError, errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useTheme } from '../lib/theme'
import { MIN_CONTRAST, TERMINAL_FONT, TERMINAL_THEMES } from './terminal-theme'
import { DirectChanges } from './direct-changes'
import { confirmAction } from './ui/ask'
import { Button } from './ui/button'
import { Input } from './ui/input'

/**
 * A shell on an execution machine: an agent session's (opened where the
 * session ran, in its worktree), one in a folder of a machine, or a
 * machine's own (its default folder). With terminalId it shows that one.
 */
export function TerminalPanel({
  workspaceId,
  agentSessionId,
  machineId,
  cwd,
  terminalId,
  initialInput,
  fill,
  onTerminal,
  onHide,
  hidden = false,
  focused = false,
  actions,
  pasteText,
}: {
  workspaceId: string
  agentSessionId?: string
  machineId?: string
  cwd?: string
  terminalId?: string
  /** Typed into the shell once it is up, without Enter: the user runs it. */
  initialInput?: string
  /** Fills its container instead of a fixed height. */
  fill?: boolean
  /** Told when an ended terminal was opened again. */
  onTerminal?: (terminal: TerminalSession) => void
  /** Shown beside other work: puts the panel away, leaving the shell running. */
  onHide?: () => void
  /** Kept alive behind another view: it goes on receiving output, but nobody is looking. */
  hidden?: boolean
  /** Takes the keyboard when it comes into view. */
  focused?: boolean
  /** More buttons for the header. */
  actions?: ReactNode
  /** Set to what puts text at the cursor, without Enter; false when this panel may not type. */
  pasteText?: RefObject<((text: string) => boolean) | null>
}) {
  const { t } = useI18n()
  const { resolved: appTheme } = useTheme()
  const [size, setSize] = useState({ cols: 120, rows: 32 })
  const [terminal, setTerminal] = useState<TerminalSession | null>(null)
  const [error, setError] = useState('')
  const [hasOutput, setHasOutput] = useState(false)
  const [gap, setGap] = useState(false)
  const [needle, setNeedle] = useState<string | null>(null)
  const [exact, setExact] = useState(false)
  const [matches, setMatches] = useState('')
  const finder = useRef<SearchAddon | null>(null)
  const search = (previous = false) => {
    if (!needle) return
    finder.current?.[previous ? 'findPrevious' : 'findNext'](needle, { caseSensitive: exact, decorations: { matchBackground: '#745910', matchOverviewRuler: '#fbbf24', activeMatchBackground: '#1d4ed8', activeMatchColorOverviewRuler: '#60a5fa' } })
  }
  const clearSearch = () => {
    finder.current?.clearDecorations()
    termRef.current?.clearSelection()
    setMatches('')
  }
  const lastSeq = useRef(0)
  const created = useRef(false)
  const hostRef = useRef<HTMLDivElement>(null)
  const termRef = useRef<XTerm | null>(null)
  const inputRef = useRef<(data: string) => void>(() => {})
  const [lease, setLease] = useState<number | null>(null)
  // Socket events can revoke control before React renders the new toolbar.
  const leaseRef = useRef(0)
  const previousTerminalID = useRef('')
  const socketRef = useRef<WebSocket | null>(null)
  const endedRef = useRef(false)
  /** Old output handed to xterm that it has not drawn yet. */
  const replaying = useRef(0)
  // Never replay keystrokes over HTTP after a disconnect or handover.
  const sendFrame = (frame: Omit<TerminalFrame, 'terminal' | 'seq'>) => {
    const socket = socketRef.current
    if (!socket || socket.readyState !== WebSocket.OPEN) return false
    if (frame.type !== 'takeover' && (!leaseRef.current || leaseRef.current !== lease)) return false
    socket.send(JSON.stringify({ ...frame, lease: leaseRef.current }))
    return true
  }

  const ended = terminal?.status === 'exited' || terminal?.status === 'closed'
  const client = useQueryClient()
  const { data: list } = useQuery({
    queryKey: ['terminal-sessions'],
    queryFn: api.listTerminalSessions,
    refetchInterval: 5000,
  })

  const target = {
    workspaceId,
    agentSessionId,
    machineId: machineId ?? terminal?.machineId,
    cwd: cwd ?? terminal?.cwd,
    // The size that fits the panel, so the shell starts at it.
    cols: termRef.current?.cols ?? size.cols,
    rows: termRef.current?.rows ?? size.rows,
  }

  useEffect(() => {
    if (terminal || created.current || !list) return
    if (terminalId) {
      const found = list.items.find((x) => x.id === terminalId)
      if (found) setTerminal(found)
      else setError(t('terminal.gone'))
      return
    }
    const existing = list.items.find(
      (x) =>
        x.status !== 'exited' &&
        x.status !== 'closed' &&
        (agentSessionId
          ? x.agentSessionId === agentSessionId
          : !x.agentSessionId && x.machineId === machineId && (x.cwd ?? '') === (cwd ?? '')),
    )
    if (existing) {
      setTerminal(existing)
      return
    }
    created.current = true
    api
      .createTerminalSession(target)
      .then((made) => {
        // Listed at once, so a panel hidden and shown again before the next
        // refresh finds this shell instead of starting another.
        client.setQueryData<typeof list>(['terminal-sessions'], (current) =>
          current && !current.items.some((x) => x.id === made.id) ? { ...current, items: [made, ...current.items] } : current)
        setTerminal(made)
      })
      .catch((e) => setError(String(e.message ?? e)))
    // target is rebuilt every render from these props.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [list, agentSessionId, machineId, cwd, terminalId, workspaceId, terminal])

  useEffect(() => {
    const host = hostRef.current
    if (!host) return
    const term = new XTerm({ allowProposedApi: true,
      cursorBlink: true,
      disableStdin: true,
      fontFamily: TERMINAL_FONT,
      fontSize: 13,
      lineHeight: 1.2,
      scrollback: 5000,
      theme: TERMINAL_THEMES[appTheme],
      minimumContrastRatio: MIN_CONTRAST[appTheme],
    })
    const fit = new FitAddon()
    term.loadAddon(fit)
    const addon = new SearchAddon()
    term.loadAddon(addon)
    finder.current = addon
    addon.onDidChangeResults(({ resultIndex, resultCount }) => setMatches(`${resultIndex + 1}/${resultCount}`))
    term.open(host)
    // Draw on the GPU, which keeps up with heavy output. Without WebGL2, or
    // once the browser drops the context, xterm falls back to its DOM renderer.
    try {
      const webgl = new WebglAddon()
      webgl.onContextLoss(() => webgl.dispose())
      term.loadAddon(webgl)
    } catch {
      // No WebGL2 here; the DOM renderer already draws.
    }
    termRef.current = term
    // Fit to the panel whenever it changes size; a hidden panel has no size
    // to fit and keeps the last one.
    let frame = 0
    const refit = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(() => {
        if (host.clientWidth > 0 && host.clientHeight > 0 && fit.proposeDimensions()) fit.fit()
      })
    }
    const observer = new ResizeObserver(refit)
    observer.observe(host)
    refit()
    const resized = term.onResize(({ cols, rows }) => setSize({ cols, rows }))
    let pressed = ''
    const keys = term.onKey(({ key }) => { pressed = key })
    const disposable = term.onData((data) => {
      // Programs ask the terminal about itself. Replaying that makes xterm
      // answer again, long after, into whatever has the keyboard now.
      // Some keys look like an answer (Shift+F3), so those pressed always pass.
      const typed = pressed === data
      pressed = ''
      if (!typed && replaying.current > 0 && TERMINAL_REPLY.test(data)) return
      inputRef.current(data)
    })
    const parsed = term.onWriteParsed(() => term.refresh(0, term.rows - 1))
    term.focus()
    return () => {
      cancelAnimationFrame(frame)
      observer.disconnect()
      resized.dispose()
      keys.dispose()
      disposable.dispose()
      parsed.dispose()
      finder.current = null
      term.dispose()
      termRef.current = null
    }
    // The theme is applied by its own effect; this one builds the terminal once.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    const term = termRef.current
    if (!term) return
    term.options.theme = TERMINAL_THEMES[appTheme]
    term.options.minimumContrastRatio = MIN_CONTRAST[appTheme]
  }, [appTheme])

  // Tell the machine the size that fits, once it settles, so full-screen
  // programs draw to the panel. Only a running shell can take it.
  const running = terminal?.status === 'running'
  useEffect(() => {
    if (!terminal?.id || !running || !lease) return
    const timer = window.setTimeout(() => {
      sendFrame({ type: 'resize', ...size })
    }, 100)
    return () => window.clearTimeout(timer)
    // Reapply local geometry on every grant, even if this panel never resized.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [terminal?.id, running, size.cols, size.rows, lease])

  useEffect(() => {
    if (!terminal?.id) return
    if (previousTerminalID.current && previousTerminalID.current !== terminal.id) {
      lastSeq.current = 0
      setHasOutput(false)
      setNeedle(null)
      setGap(false)
      termRef.current?.reset()
    }
    previousTerminalID.current = terminal.id
  }, [terminal?.id])

  // Output, state and program status arrive over a socket as they happen;
  // input and resizes go back the same way. A dropped socket reconnects and
  // replays from the last output it has.
  useEffect(() => {
    if (!terminal?.id) return
    const id = terminal.id
    let stopped = false
    let attempt = 0
    let retryTimer = 0
    let ws: WebSocket | null = null
    // Control is taken where nobody has it, but never back from whoever took it.
    let watch = false
    const updateControl = (value: number | null) => {
      leaseRef.current = value ?? 0
      setLease(value)
      if (termRef.current) termRef.current.options.disableStdin = !value
    }
    const connect = () => {
      const socket = new WebSocket(terminalSocketURL(id, lastSeq.current, watch))
      ws = socket
      socket.onopen = () => {
        if (stopped || ws !== socket) return
        attempt = 0
        socketRef.current = socket
        setError('')
      }
      socket.onmessage = (event) => {
        if (stopped || ws !== socket) return
        let frame: TerminalFrame
        try {
          frame = JSON.parse(String(event.data)) as TerminalFrame
        } catch {
          return
        }
        if (frame.type === 'control') {
          watch = !frame.lease
          updateControl(frame.lease ?? 0)
          if (frame.lease) termRef.current?.focus()
        } else if (frame.type === 'output' && frame.data && frame.seq && frame.seq > lastSeq.current) {
          if (frame.seq !== lastSeq.current + 1) setGap(true)
          lastSeq.current = frame.seq
          if (frame.old) {
            replaying.current++
            termRef.current?.write(frame.data, () => { replaying.current-- })
          } else termRef.current?.write(frame.data)
          setHasOutput(true)
        } else if (frame.type === 'terminal' && frame.terminal) {
          const next = frame.terminal
          // An absent programStatus means there is none now, not "unchanged".
          setTerminal((prev) => (prev && prev.id === next.id ? { ...prev, ...next, programStatus: next.programStatus } : prev))
        }
      }
      socket.onclose = () => {
        if (stopped || ws !== socket) return
        if (socketRef.current === socket) socketRef.current = null
        updateControl(null)
        if (endedRef.current) return
        retryTimer = window.setTimeout(connect, Math.min(500 * 2 ** attempt++, 10_000))
      }
    }
    connect()
    return () => {
      stopped = true
      updateControl(null)
      window.clearTimeout(retryTimer)
      ws?.close()
      socketRef.current = null
    }
    // sendFrame reads the socket ref; the connection follows the terminal id.
    // Reopening an ended terminal attaches anew, to be able to type in it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [terminal?.id, ended])

  const canReopen = ended || Boolean(!terminal && error && !terminalId)
  const controlled = Boolean(lease)
  // The cover over the output, until the person chooses to just read.
  const [reading, setReading] = useState(false)
  const released = useRef(false)
  useEffect(() => {
    setReading(released.current && !controlled && !ended)
    released.current = false
  }, [terminal?.id, ended, controlled])
  const covered = !reading && (canReopen || (terminal?.status === 'running' && lease === 0))
  endedRef.current = ended
  const program = mainProgramStatus(terminal?.programStatus)

  // Finished and failed programs stay until someone has seen them; an open
  // panel is someone looking.
  const finishedAt = program && (program.state === 'done' || program.state === 'error') ? program.updatedAt : undefined
  useEffect(() => {
    if (!terminal || !finishedAt || hidden) return
    const timer = window.setTimeout(() => {
      if (document.visibilityState === 'visible') void api.seenTerminalStatus(terminal.id).catch(() => undefined)
    }, 3000)
    return () => window.clearTimeout(timer)
  }, [terminal?.id, finishedAt, hidden])
  useEffect(() => {
    if (focused && !hidden) termRef.current?.focus()
  }, [focused, hidden])
  const write = (data: string) => {
    if (!terminal || ended) return
    sendFrame({ type: 'input', data })
  }
  inputRef.current = write
  useImperativeHandle(pasteText, () => (text: string) => {
    if (!running || !lease || leaseRef.current !== lease || socketRef.current?.readyState !== WebSocket.OPEN) return false
    termRef.current?.paste(text)
    termRef.current?.focus()
    return true
  }, [running, lease])

  // Wait for the prompt, so the command lands after the shell's own output.
  const typed = useRef('')
  useEffect(() => {
    if (!lease || !initialInput || !terminal || terminal.status !== 'running' || !hasOutput) return
    const key = `${terminal.id}:${initialInput}`
    if (typed.current === key) return
    typed.current = key
    write(initialInput)
    termRef.current?.focus()
    // write closes over the current terminal, which this effect tracks.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lease, initialInput, terminal?.id, terminal?.status, hasOutput])

  const close = useMutation({
    mutationFn: () => api.closeTerminalSession(terminal!.id),
    onSuccess: () => setTerminal((prev) => (prev ? { ...prev, status: 'closed' } : prev)),
  })
  const end = async () => {
    if (await confirmAction({ action: t('terminal.close'), message: t('flow.end'), danger: true })) close.mutate()
  }
  const agentCLI = ended && terminal?.cli ? { codex: 'Codex', claude: 'Claude Code' }[terminal.cli.agent] : undefined
  const reopenLabel = agentCLI ? t('terminal.resumeAgent', { name: agentCLI }) : t('flow.new')
  // Only an ended terminal is reopened, so no shell is left running unseen.
  const reopen = useMutation({
    mutationFn: async () => {
      if (!terminal) return api.createTerminalSession(target)
      try {
        return await api.reopenTerminal(terminal.id, { cols: target.cols, rows: target.rows })
      } catch (failure) {
        // A plane too old to reopen it in place starts another beside it.
        if (!(failure instanceof ApiError) || failure.code || (failure.status !== 404 && failure.status !== 405)) throw failure
        const { name } = await api.terminalSession(terminal.id).catch(() => terminal)
        return api.createTerminalSession({ ...target, name })
      }
    },
    onError: (failure) => setError(errorMessage(failure)),
    onSuccess: (t) => {
      setError('')
      typed.current = '' // the new shell has not been given it
      setTerminal(t)
      onTerminal?.(t)
    },
  })

  return (
    <div className={fill ? 'flex h-full min-h-0 flex-col bg-panel' : 'flex flex-col rounded-lg border border-line bg-panel'}>
      {/* Above the terminal, for its menus to cover it. */}
      <div className="@container/term relative z-10 flex items-center gap-2 border-b border-line px-3 py-1.5">
        <span className="hidden shrink-0 text-xs font-medium uppercase tracking-wider text-muted @[30rem]/term:inline">{t('terminal.title')}</span>
        <span className="hidden @[48rem]/term:inline font-mono text-xs text-dim">{terminal?.id.slice(-10)}</span>
        <span className={`hidden text-xs @[26rem]/term:inline ${ended ? 'text-muted' : 'text-ok'}`}>{t(ended ? 'terminal.ended' : terminal?.status === 'running' ? 'status.running' : 'work.starting')}</span>
        {!ended && lease === 0 && <span className="hidden shrink-0 text-xs text-muted @[30rem]/term:inline">{t('terminal.watch')}</span>}
        {program && <ProgramStatusBadge status={program} />}
        <div className="ml-auto flex gap-1">
          <Button size="icon" variant="ghost" title={t('flow.search')} aria-label={t('flow.search')} onClick={() => { clearSearch(); setNeedle(needle === null ? '' : null) }}>
            <Search className="h-3.5 w-3.5" />
          </Button>
          {terminal && !terminal.agentSessionId && <DirectChanges source="terminal-sessions" id={terminal.id} />}
          {!ended && lease !== null && (
            <Button size="icon" variant="ghost" title={t(lease ? 'terminal.release' : 'terminal.take')} aria-label={t(lease ? 'terminal.release' : 'terminal.take')}
              onClick={() => {
                sendFrame({ type: lease ? 'release' : 'takeover' })
                // Whoever gives control up wants to read on.
                if (lease) released.current = true
              }}>
              {lease ? <KeyboardOff className="h-3.5 w-3.5" /> : <Keyboard className="h-3.5 w-3.5" />}
            </Button>
          )}
          {canReopen ? (
            <Button size="icon" variant="ghost" title={agentCLI ? reopenLabel : t('flow.newHint')} aria-label={reopenLabel} onClick={() => reopen.mutate()} disabled={reopen.isPending}>
              <RotateCw className="h-3.5 w-3.5" />
            </Button>
          ) : (
            // A disabled button shows no tooltip of its own.
            <span title={terminal && !lease ? t('terminal.endNeedsControl') : t('terminal.close')}>
              <Button size="icon" variant="ghost" aria-label={t('terminal.close')} onClick={() => void end()} disabled={!terminal || !lease || close.isPending}>
                <Power className="h-3.5 w-3.5" />
              </Button>
            </span>
          )}
          {actions}
          {onHide && (
            <Button size="icon" variant="ghost" onClick={onHide} title={t('terminal.hide')} aria-label={t('terminal.hide')}>
              <X className="h-3.5 w-3.5" />
            </Button>
          )}
        </div>
      </div>
      {gap && <p className="text-sm text-warn">{t('flow.gap')}</p>}
      {needle !== null && <div className="flex items-center gap-2 px-2 text-sm">
        <Input autoFocus data-own-escape className="h-7 min-w-0 flex-1" placeholder={t('flow.search')} value={needle} maxLength={256}
          onChange={e => { clearSearch(); setNeedle(e.target.value) }}
          onKeyDown={e => { if (e.key === 'Enter') search(e.shiftKey); if (e.key === 'Escape') { clearSearch(); setNeedle(null) } }} />
        <span>{matches}</span>
        <Button size="icon" variant="ghost" aria-pressed={exact} title={t('flow.matchCase')} aria-label={t('flow.matchCase')} className={exact ? 'bg-panel2 text-fg' : ''}
          onClick={() => { clearSearch(); setExact(!exact) }}><CaseSensitive className="h-4 w-4" /></Button>
        <Button size="icon" variant="ghost" title={t('flow.prevMatch')} aria-label={t('flow.prevMatch')} onClick={() => search(true)}><ChevronUp className="h-3.5 w-3.5" /></Button>
        <Button size="icon" variant="ghost" title={t('flow.nextMatch')} aria-label={t('flow.nextMatch')} onClick={() => search()}><ChevronDown className="h-3.5 w-3.5" /></Button>
        <Button size="sm" variant="ghost" onClick={() => { clearSearch(); termRef.current?.scrollToBottom() }}>{t('flow.latest')}</Button>
      </div>}
      <div className={`relative w-full overflow-hidden px-2 py-1.5 ${fill ? 'min-h-0 flex-1' : 'h-[560px]'}`}>
        {/* Isolated, or xterm's own layers would lie over the cover and take its clicks. */}
        <div ref={hostRef} className="isolate h-full w-full" onClick={() => termRef.current?.focus()} />
        {!hasOutput && !error && !ended && (
          <div className="pointer-events-none absolute inset-0 flex items-center justify-center gap-2 text-sm text-muted">
            {(terminal?.status === 'pending' || !terminal) && <Loader2 className="h-3 w-3 animate-spin" />}
            {t('terminal.waiting')}
          </div>
        )}
        {covered && (
          <div className="absolute inset-0 flex items-center justify-center bg-panel/70 p-4">
            <div className="flex max-w-sm flex-col items-center gap-3 rounded-lg border border-line bg-panel px-6 py-4 text-center shadow-lg">
              <p className="text-sm text-muted">{canReopen ? ended ? (agentCLI ? t('terminal.endedAgentHint', { name: agentCLI }) : t('terminal.endedHint')) : t('terminal.notStarted') : t('terminal.controlledElsewhere')}</p>
              <div className="flex gap-2">
                {canReopen ? (
                  <Button variant="primary" onClick={() => reopen.mutate()} disabled={reopen.isPending}>
                    <RotateCw className="h-3.5 w-3.5" /> {reopenLabel}
                  </Button>
                ) : (
                  <Button variant="primary" onClick={() => sendFrame({ type: 'takeover' })}>
                    <Keyboard className="h-3.5 w-3.5" /> {t('terminal.take')}
                  </Button>
                )}
                {(!canReopen || hasOutput) && <Button variant="ghost" onClick={() => setReading(true)}>{t(canReopen ? 'terminal.viewOutput' : 'terminal.watch')}</Button>}
              </div>
            </div>
          </div>
        )}
      </div>
      {error && <p className="border-t border-line px-3 py-1 text-xs text-err">{error}</p>}
      <p className="border-t border-line px-3 py-1 text-xs text-dim">
        {size.cols}×{size.rows} · {t('terminal.xtermHint')}
      </p>
    </div>
  )
}

const PROGRAM_RANK: Record<ProgramStatus['state'], number> = { blocked: 4, error: 3, working: 2, done: 1, idle: 0 }

/** The record that most needs a look: a wait, then a failure, work, a finish. */
export function mainProgramStatus(records?: ProgramStatus[]): ProgramStatus | undefined {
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

export function ProgramStatusBadge({ status, compact }: { status: ProgramStatus; compact?: boolean }) {
  const { t } = useI18n()
  const label =
    status.state === 'blocked' && status.kind
      ? t(`terminal.program.${status.kind}`)
      : t(`terminal.program.${status.state as 'working' | 'blocked' | 'done' | 'error'}`)
  // msg and title come from the program: plain text only, never markup.
  const detail = status.msg || status.title
  return (
    <span
      className={`flex min-w-0 items-center gap-1 rounded px-1.5 py-0.5 text-xs ${compact ? 'max-w-full' : 'max-w-[50%]'} ${PROGRAM_TONE[status.state]}`}
      title={detail}
    >
      {status.state === 'working' && <Loader2 className="h-3 w-3 shrink-0 animate-spin" />}
      <span className="shrink-0">
        {status.app ? `${status.app} · ` : ''}
        {label}
        {status.state === 'working' && status.progress !== undefined ? ` ${status.progress}%` : ''}
      </span>
      {detail && !compact && <span className="truncate opacity-80">{detail}</span>}
    </span>
  )
}

interface TerminalFrame {
  type: 'input' | 'output' | 'resize' | 'terminal' | 'close' | 'control' | 'takeover' | 'release'
  lease?: number
  data?: string
  seq?: number
  /** Printed well before this viewer attached. */
  old?: boolean
  cols?: number
  rows?: number
  terminal?: TerminalSession
}

// What xterm itself answers: cursor position, attributes, colours, modes,
// keyboard protocol, focus. Keys never look like these.
const TERMINAL_REPLY = /^(\x1b\[[?>]?[\d;]*(R|c|n|\$y|t)|\x1b\[\?\d*u|\x1b\][\d;]+(rgb|#)[^\x07\x1b]*(\x07|\x1b\\)|\x1bP[^\x1b]*\x1b\\|\x1b\[[IO])+$/

function terminalSocketURL(id: string, after: number, watch: boolean) {
  const scheme = window.location.protocol === 'https:' ? 'wss' : 'ws'
  return `${scheme}://${window.location.host}/api/v1/terminal-sessions/${encodeURIComponent(id)}/ws?after=${after}&mode=${watch ? 'watch' : 'auto'}`
}
