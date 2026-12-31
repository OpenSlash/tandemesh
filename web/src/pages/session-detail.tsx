import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, GitCompare, Globe, Paperclip, RotateCcw, Search, Sparkles, SquareTerminal, X } from 'lucide-react'
import { ChatHeader } from '../components/chat-header'
import { Composer } from '../components/composer'
import { LiveThread } from '../components/live-thread'
import { ChatModel } from '../components/model-select'
import { PreviewPanel, type OnPick } from '../components/preview-panel'
import { SessionAsks } from '../components/session-asks'
import { SessionChanges } from '../components/session-changes'
import { SideDock, SideToggle } from '../components/side-dock'
import { statusLabel } from '../components/status'
import { HandOffBar, LeadChatActions, PlanDiscussionBanner } from '../components/task-execution-panel'
import { TerminalPanel } from '../components/terminal-panel'
import { Button } from '../components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '../components/ui/dropdown-menu'
import { Input } from '../components/ui/input'
import { useAgentName } from '../lib/agent-label'
import { api, type SessionMessage } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { pickedNote } from '../lib/preview'
import { sayInSession, takesMessages } from '../lib/run'
import { lastReply as lastReplyOf, sessionChat } from '../lib/transcript'
import { cn, isComposing, unsent } from '../lib/utils'
import { waitText } from '../lib/wait'
import { useWorkspace } from '../lib/workspace'

interface TranscriptCache {
  messages: SessionMessage[]
  /** Pages further back; empty at the start of the transcript. */
  before: string
  /** Newest stored message id; the live stream resumes after it. */
  cursor: string
}

type Attachment = { name: string; content: string; image?: boolean; dataUrl?: string }

const BUSY = ['queued', 'leased', 'preparing', 'running', 'finalizing']

// useNow is the current time, refreshed every interval ms while interval > 0.
function useNow(interval: number): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!interval) return
    setNow(Date.now())
    const timer = setInterval(() => setNow(Date.now()), interval)
    return () => clearInterval(timer)
  }, [interval])
  return now
}

export default function SessionDetailPage() {
  const { id = '' } = useParams()
  return <SessionDetail key={id} id={id} />
}

/**
 * An agent session on the plane, in the same conversation frame as a direct
 * one: the shared thread and composer, with the session's own add-ons beside
 * and above them.
 */
function SessionDetail({ id }: { id: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [prompt, setPrompt] = useState('')
  const [attachments, setAttachments] = useState<Attachment[]>([])
  const [side, setSide] = useState<'' | 'changes' | 'preview' | 'terminal'>('')
  const [titleDraft, setTitleDraft] = useState<string | null>(null)
  const [searching, setSearching] = useState(false)
  const fileRef = useRef<HTMLInputElement>(null)
  const { data } = useQuery({ queryKey: ['session', id], queryFn: () => api.session(id), refetchInterval: 4000 })
  const sess = data?.session
  // A session started as a terminal opens with its shell beside it.
  const opened = useRef(false)
  useEffect(() => {
    if (!sess || opened.current) return
    opened.current = true
    if (sess.mode === 'terminal') setSide('terminal')
  }, [sess])

  // The transcript cache holds every page loaded so far plus what the live
  // stream added, so returning to a session shows it at once and the stream
  // resumes from `cursor` instead of replaying.
  const messagesKey = useMemo(() => ['session-messages', id], [id])
  const { data: msgData } = useQuery({
    queryKey: messagesKey,
    queryFn: async (): Promise<TranscriptCache> => {
      const page = await api.sessionMessages(id)
      const prev = qc.getQueryData<TranscriptCache>(messagesKey)
      const first = page.messages[0]?.id
      const cursor = page.cursor ?? ''
      // A refetch replaces the newest page; keep older pages already loaded
      // and anything the stream delivered after the page was read.
      const older = prev && first ? prev.messages.filter((m) => m.id && m.id < first) : []
      const newer = prev && cursor ? prev.messages.filter((m) => m.id && m.id > cursor) : []
      return {
        messages: [...older, ...page.messages, ...newer],
        before: older.length > 0 ? prev?.before ?? '' : page.before ?? '',
        cursor: newer.length > 0 ? prev?.cursor ?? cursor : cursor,
      }
    },
    staleTime: Infinity,
    gcTime: 30 * 60 * 1000,
  })
  const transcriptReady = Boolean(msgData)
  useEffect(() => {
    if (!transcriptReady) return
    const after = qc.getQueryData<TranscriptCache>(messagesKey)?.cursor ?? ''
    const source = new EventSource(`/api/v1/sessions/${id}/events?after=${encodeURIComponent(after)}`)
    source.onmessage = (event) => {
      try {
        const message = JSON.parse(event.data) as SessionMessage
        qc.setQueryData<TranscriptCache>(messagesKey, (prev) => {
          if (!prev) return prev
          if (message.id && prev.messages.some((item) => item.id === message.id)) return prev
          return { ...prev, messages: [...prev.messages, message], cursor: message.id || prev.cursor }
        })
      } catch {
        // A frame that does not parse is not a message; the next refetch has it.
      }
    }
    source.addEventListener('end', () => source.close())
    return () => source.close()
  }, [id, transcriptReady, qc, messagesKey])
  const loadOlder = useMutation({
    mutationFn: () => api.sessionMessages(id, msgData?.before),
    onSuccess: (page) => {
      qc.setQueryData<TranscriptCache>(messagesKey, (prev) =>
        prev ? { ...prev, messages: [...page.messages, ...prev.messages], before: page.before ?? '' } : prev,
      )
    },
  })
  const messages = useMemo(() => sessionChat(msgData?.messages ?? []), [msgData?.messages])
  const lastReply = lastReplyOf(messages)

  const { workspaceId } = useWorkspace()
  // The session's own workspace names its agent; the one selected in the
  // sidebar may be another.
  const agentsWorkspace = sess?.workspaceId || workspaceId
  const { data: agentsData } = useQuery({ queryKey: ['agents', agentsWorkspace], queryFn: () => api.agents(agentsWorkspace) })
  const agent = agentsData?.items.find((item) => item.id === sess?.agentId)
  const agentName = useAgentName()(sess?.agentId)
  const agentModel = sess?.model || agent?.model
  const { data: machinesData } = useQuery({ queryKey: ['machines'], queryFn: api.machines, refetchInterval: 15000 })
  const { data: skillsData } = useQuery({ queryKey: ['skills', workspaceId], queryFn: () => api.skills(workspaceId) })
  const agentSkills = (skillsData?.items ?? []).filter((skill) => skill.enabled).map((skill) => skill.name)

  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ['session', id] })
    void qc.invalidateQueries({ queryKey: messagesKey })
    void qc.invalidateQueries({ queryKey: ['sessions'] })
  }
  const setModel = useMutation({ mutationFn: (model: string) => api.setSessionModel(id, model), onSuccess: refresh })
  const sentPrompt = useRef('')
  const send = useMutation({
    mutationFn: (text: string) => sayInSession(id, text, { runId: sess?.lastRunId, status: sess?.lastRunStatus }),
    onSuccess: () => {
      setPrompt((current) => unsent(current, sentPrompt.current))
      setAttachments([])
      refresh()
    },
  })
  const regenerate = useMutation({ mutationFn: () => api.regenerateSession(id), onSuccess: refresh })
  const editMessage = useMutation({
    mutationFn: async ({ key, text }: { key: string; text: string }) => {
      await api.editSessionMessage(id, key, text)
      return api.createSessionRun(id, { prompt: text, skipUserMessage: true })
    },
    onSuccess: refresh,
  })
  const rename = useMutation({ mutationFn: (title: string) => api.renameSession(id, title), onSuccess: () => { setTitleDraft(null); refresh() } })
  const stop = useMutation({ mutationFn: () => api.stopSession(id), onSuccess: refresh })
  const retry = useMutation({ mutationFn: () => api.retryRun(sess?.lastRunId ?? ''), onSuccess: refresh })

  const busy = BUSY.includes(sess?.lastRunStatus ?? '')
  const waiting = sess?.lastRunStatus === 'waiting_approval'
  const queued = sess?.lastRunStatus === 'queued'
  const closed = sess?.status === 'closed'
  // How long the agent has said nothing, so a turn stuck on its model reads
  // as stuck instead of busy. A tool still running (tests, a build) is quiet on purpose.
  const now = useNow(busy ? 15000 : 0)
  const lastActivity = msgData?.messages[msgData.messages.length - 1]?.ts ?? 0
  const toolRunning = messages.at(-1)?.kind === 'tool' && !messages.at(-1)?.result
  const silentMinutes = busy && !queued && lastActivity && !toolRunning ? Math.floor((now - lastActivity) / 60000) : 0

  const submit = () => {
    if ((!prompt.trim() && attachments.length === 0) || send.isPending) return
    let text = prompt
    for (const attachment of attachments) {
      text += attachment.image && attachment.dataUrl
        ? `\n\n![${attachment.name}](${attachment.dataUrl})`
        : `\n\nAttached file: ${attachment.name}\n\`\`\`\n${attachment.content}\n\`\`\``
    }
    sentPrompt.current = prompt
    send.mutate(text)
  }
  const addFiles = async (files: FileList | null) => {
    if (!files) return
    const next: Attachment[] = []
    for (const file of Array.from(files)) {
      if (file.type.startsWith('image/')) {
        if (file.size > 2_000_000) continue
        const dataUrl = await new Promise<string>((resolve) => {
          const reader = new FileReader()
          reader.onload = () => resolve(String(reader.result ?? ''))
          reader.readAsDataURL(file)
        })
        if (dataUrl) next.push({ name: file.name, content: '', image: true, dataUrl })
        continue
      }
      if (file.size > 200_000) continue
      next.push({ name: file.name, content: await file.text() })
    }
    if (next.length > 0) setAttachments((current) => [...current, ...next])
  }
  const pickToChat: OnPick = (wish, port, element) => {
    const note = pickedNote(wish, port, element)
    setPrompt((value) => (value.trim() ? `${value.trimEnd()}\n\n${note}` : note))
    return true
  }
  const saveTitle = () => {
    const next = titleDraft?.trim()
    if (next && next !== sess?.title) rename.mutate(next)
    else setTitleDraft(null)
  }
  const failure = send.error ?? setModel.error ?? editMessage.error ?? regenerate.error ?? stop.error ?? retry.error ?? rename.error

  const title = titleDraft !== null ? (
    <Input autoFocus value={titleDraft} onChange={(event) => setTitleDraft(event.target.value)} onBlur={saveTitle} className="h-6 text-base font-medium"
      onKeyDown={(event) => {
        if (isComposing(event)) return
        if (event.key === 'Enter') {
          event.preventDefault()
          saveTitle()
        }
        if (event.key === 'Escape') setTitleDraft(null)
      }} />
  ) : (
    <button type="button" className="min-w-0 truncate text-left" title={t('session.rename')} onClick={() => setTitleDraft(sess?.title ?? '')}>
      {sess?.title ?? t('page.session')}
    </button>
  )
  const subtitle = [
    agentName,
    sess?.backend || sess?.mode,
    agentModel,
    sess?.reasoning && t('session.reasoning', { level: sess.reasoning }),
    sess?.createdBy && sess.createdBy !== 'system' && sess.createdBy,
    sess?.repo,
  ].filter(Boolean).join(' · ')
  const status = waiting ? (
    <span className="text-xs text-warn">{t('session.waitingForYou')}</span>
  ) : busy ? (
    <span className="animate-pulse text-xs text-warn">{queued ? t('session.queued') : t('session.working')}</span>
  ) : sess && sess.status !== 'active' ? (
    <span className="text-xs text-muted">{statusLabel(t, sess.status)}</span>
  ) : null

  return (
    <section className="@container/section flex h-full min-h-0 min-w-0">
      <div className={cn('flex min-w-[320px] flex-1 flex-col overflow-hidden', side && 'hidden @[40rem]/section:flex')}>
        <ChatHeader
          live={busy}
          title={<span className="flex min-w-0 items-center gap-2">
            <Link to="/sessions" className="shrink-0 text-muted hover:text-fg" aria-label={t('nav.sessions')}><ArrowLeft className="h-3.5 w-3.5" /></Link>
            {title}
          </span>}
          subtitle={subtitle}
          status={status}
          actions={<>
            {!busy && (sess?.lastRunStatus === 'failed' || sess?.lastRunStatus === 'cancelled') && (
              <Button size="icon" variant="ghost" disabled={retry.isPending || !sess?.lastRunId} onClick={() => retry.mutate()} title={t('session.retry')} aria-label={t('session.retry')}>
                <RotateCcw className="h-3.5 w-3.5" />
              </Button>
            )}
            <SideToggle icon={Search} label={t('thread.search')} hideLabel={t('thread.hideSearch')} active={searching} onClick={() => setSearching(!searching)} />
            {([
              ['changes', GitCompare, 'directGit.title', 'directGit.hide'],
              ['preview', Globe, 'preview.title', 'preview.hide'],
              ['terminal', SquareTerminal, 'live.sideTerminal', 'terminal.hide'],
            ] as const).map(([kind, Icon, label, hide]) => (
              <SideToggle key={kind} icon={Icon} label={t(label)} hideLabel={t(hide)} active={side === kind} onClick={() => setSide(side === kind ? '' : kind)} />
            ))}
          </>}
        />
        {sess?.taskId && <PlanDiscussionBanner taskId={sess.taskId} lastReply={lastReply} />}
        {sess?.groupRunId && <LeadChatActions session={sess} lastReply={lastReply} />}
        {sess?.groupId && !sess.groupRunId && !closed && <HandOffBar session={sess} lastReply={lastReply} />}
        {!msgData ? (
          <div className="flex flex-1 items-center justify-center text-sm text-muted">{t('common.loading')}</div>
        ) : (
          <LiveThread
            messages={messages}
            busy={busy}
            empty={t('session.noMessages')}
            older={msgData.before ? { load: () => loadOlder.mutate(), loading: loadOlder.isPending } : undefined}
            onEdit={closed ? undefined : (key, text) => editMessage.mutateAsync({ key, text })}
            editing={editMessage.isPending}
            onRegenerate={closed ? undefined : () => regenerate.mutate()}
            regenerating={regenerate.isPending}
            search={searching ? { onClose: () => setSearching(false) } : undefined}
          />
        )}
        <SessionAsks sessionId={id} runId={sess?.lastRunId} />
        {(queued || silentMinutes >= 3 || (!busy && sess?.waitingFor)) && (
          <p role="status" className="border-t border-line px-3 py-1.5 text-xs text-warn">
            {silentMinutes >= 3 ? t('session.silent', { minutes: silentMinutes }) : sess?.waitingFor ? waitText(t, sess.waitingFor) : t('session.queuedHint')}
          </p>
        )}
        {sess && !closed && (
          <div className="border-t border-line p-3">
            {attachments.length > 0 && (
              <div className="mb-2 flex flex-wrap gap-1">
                {attachments.map((attachment, index) => (
                  <span key={`${attachment.name}-${index}`} className="flex items-center gap-1 rounded border border-line bg-panel2 px-1.5 py-0.5 text-xs text-muted">
                    {attachment.image && attachment.dataUrl && <img src={attachment.dataUrl} alt={attachment.name} className="h-9 w-9 rounded object-cover" />}
                    {attachment.name}
                    <Button size="icon-inline" variant="ghost" type="button" aria-label={`${t('common.remove')} ${attachment.name}`}
                      onClick={() => setAttachments((current) => current.filter((_, i) => i !== index))}>
                      <X className="h-3 w-3" />
                    </Button>
                  </span>
                ))}
              </div>
            )}
            {failure && <p role="alert" className="pb-1.5 text-xs text-err">{errorMessage(failure)}</p>}
            <input ref={fileRef} type="file" multiple className="hidden"
              onChange={(event) => {
                void addFiles(event.target.files)
                event.target.value = ''
              }} />
            <Composer
              value={prompt}
              onChange={setPrompt}
              onSubmit={submit}
              canSend={Boolean(prompt.trim()) || attachments.length > 0}
              sending={send.isPending}
              placeholder={t(takesMessages(sess.lastRunStatus) ? 'session.tellPlaceholder' : 'session.promptPlaceholder')}
              sendTitle={t('session.send')}
              // One button: stop while the agent works and nothing is typed, otherwise send.
              stop={busy && !prompt.trim() && attachments.length === 0 ? { onClick: () => stop.mutate(), title: t('session.stop') } : undefined}
              tools={<>
                <Button type="button" size="icon" variant="ghost" onClick={() => fileRef.current?.click()} title={t('session.attach')} aria-label={t('session.attach')}>
                  <Paperclip className="h-3.5 w-3.5" />
                </Button>
                {agentSkills.length > 0 && (
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button type="button" size="icon" variant="ghost" title={t('session.useSkill')} aria-label={t('session.useSkill')}>
                        <Sparkles className="h-3.5 w-3.5" />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent side="top" align="start" className="w-52">
                      {agentSkills.map((skill) => (
                        <DropdownMenuItem key={skill} onSelect={() => setPrompt((value) => `${value}${value ? '\n\n' : ''}Use the ${skill} skill.`)}>
                          <span className="truncate">{skill}</span>
                        </DropdownMenuItem>
                      ))}
                    </DropdownMenuContent>
                  </DropdownMenu>
                )}
                <ChatModel
                  machines={machinesData?.items ?? []}
                  runtime={sess.backend || agent?.backend || ''}
                  machineId={agent?.machineId}
                  value={agentModel ?? ''}
                  onChange={(model) => setModel.mutate(model)}
                  disabled={setModel.isPending}
                />
              </>}
            />
          </div>
        )}
      </div>
      {side && sess && (
        <SideDock kind={side} half={side === 'terminal'}>
          {side === 'changes' ? (
            <SessionChanges session={sess} onHide={() => setSide('')} />
          ) : side === 'preview' ? (
            <PreviewPanel source="sessions" id={id} onHide={() => setSide('')} onPick={closed ? undefined : pickToChat} />
          ) : (
            <TerminalPanel workspaceId={sess.workspaceId} agentSessionId={sess.id} fill onHide={() => setSide('')} />
          )}
        </SideDock>
      )}
    </section>
  )
}
