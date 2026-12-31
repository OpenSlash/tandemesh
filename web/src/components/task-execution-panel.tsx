import { useEffect, useRef, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { MessagesSquare, ShieldAlert, Users } from 'lucide-react'
import { api, type AgentSession, type DecisionGate } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { Markdown } from './markdown'
import { cn } from '../lib/utils'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Textarea } from './ui/textarea'

/**
 * PendingDecision puts the task's open decisions above everything else. A
 * link ending in #decision scrolls to it and flashes it, so Needs you lands
 * on what it asks for.
 */
export function PendingDecision({ taskId }: { taskId: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { hash, state } = useLocation()
  const draft = (state as { decisionDraft?: string } | null)?.decisionDraft
  const ref = useRef<HTMLDivElement>(null)
  const [flash, setFlash] = useState(false)
  const { data } = useQuery({
    queryKey: ['task-gates', taskId],
    queryFn: () => api.listGates(taskId),
    refetchInterval: 4000,
  })
  const resolve = useResolveGate(taskId)
  const discuss = useDiscussPlan(taskId)
  const open = (data?.gates ?? []).filter((g) => g.status === 'open')
  const ready = open.length > 0
  useEffect(() => {
    if (hash !== '#decision' || !ready) return
    ref.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    setFlash(true)
    const timer = setTimeout(() => setFlash(false), 2400)
    return () => clearTimeout(timer)
  }, [hash, ready])
  if (!ready) return null
  return (
    <div
      id="decision"
      ref={ref}
      className={cn(
        'mt-5 scroll-mt-4 rounded-lg border border-warn/60 bg-warn/5 p-4 transition-shadow duration-500',
        flash && 'ring-4 ring-warn/50',
      )}
    >
      <h2 className="flex items-center gap-1.5 text-base font-semibold text-warn">
        <ShieldAlert className="h-4 w-4" />
        {t('task.pendingDecision')}
      </h2>
      <p className="mt-0.5 text-sm text-muted">{t('task.pendingDecisionHint')}</p>
      <div className="mt-3 space-y-2">
        {open.map((g) => (
          <GateItem
            key={g.id}
            gate={g}
            busy={resolve.isPending}
            onResolve={(resolution) => resolve.mutate({ id: g.id, resolution })}
            onDiscuss={discuss.canDiscuss(g.id) ? () => discuss.open(g.id) : undefined}
            discussing={discuss.pending}
            initialNote={draft}
          />
        ))}
      </div>
    </div>
  )
}

function useResolveGate(taskId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, resolution }: { id: string; resolution: string }) => api.resolveGate(id, resolution),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['task-gates', taskId] })
      void qc.invalidateQueries({ queryKey: ['task', taskId] })
      void qc.invalidateQueries({ queryKey: ['task-group-runs', taskId] })
      void qc.invalidateQueries({ queryKey: ['attention'] })
    },
  })
}

// useDiscussPlan opens a chat with the lead about a plan gate, when the gate
// belongs to a group run waiting on it.
function useDiscussPlan(taskId: string) {
  const navigate = useNavigate()
  const { data } = useQuery({
    queryKey: ['task-group-runs', taskId],
    queryFn: () => api.taskGroupRuns(taskId),
    refetchInterval: 5000,
  })
  const runFor = (gateId: string) => (data?.items ?? []).find((gr) => gr.gateId === gateId && gr.status === 'running')
  const start = useMutation({
    mutationFn: (groupRunId: string) => api.discussGroupPlan(groupRunId),
    onSuccess: (session) => navigate(`/sessions/${session.id}`),
  })
  return {
    canDiscuss: (gateId: string) => !!runFor(gateId),
    open: (gateId: string) => {
      const gr = runFor(gateId)
      if (gr) start.mutate(gr.id)
    },
    pending: start.isPending,
  }
}

/**
 * PlanDiscussionBanner tells a chat about a task that its plan still waits
 * for a decision, and takes the person back to decide, optionally carrying
 * the agent's last reply as the text to approve with or send back.
 */
export function PlanDiscussionBanner({ taskId, lastReply }: { taskId: string; lastReply?: string }) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const { data } = useQuery({
    queryKey: ['task-gates', taskId],
    queryFn: () => api.listGates(taskId),
    refetchInterval: 4000,
  })
  const waiting = (data?.gates ?? []).some((g) => g.status === 'open' && g.options?.length === 1 && g.options[0] === 'approved')
  if (!waiting) return null
  const back = (draft?: string) => navigate(`/tasks/${taskId}#decision`, { state: draft ? { decisionDraft: draft } : undefined })
  return (
    <div className="flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1 border-b border-warn/40 bg-warn/5 px-3 py-1.5 text-sm">
      <ShieldAlert className="h-3.5 w-3.5 shrink-0 text-warn" />
      <span className="text-warn">{t('session.planWaiting')}</span>
      <span className="ml-auto flex items-center gap-3">
        {lastReply && (
          <button className="text-accent2 hover:underline" title={t('session.backWithReplyHint')} onClick={() => back(lastReply)}>
            {t('session.backWithReply')}
          </button>
        )}
        <button className="text-muted hover:text-fg" onClick={() => back()}>
          {t('session.backToDecide')}
        </button>
      </span>
    </div>
  )
}

/**
 * LeadChatActions carries what the lead said back into its group run when no
 * plan waits: a team note the members read in their next step while the run
 * works, or a new run of the group once it has ended. The text can be edited
 * first.
 */
export function LeadChatActions({ session, lastReply }: { session: AgentSession; lastReply?: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const taskId = session.taskId ?? ''
  const [draft, setDraft] = useState<string | null>(null)
  const [added, setAdded] = useState(false)
  const { data } = useQuery({
    queryKey: ['task-group-runs', taskId],
    queryFn: () => api.taskGroupRuns(taskId),
    enabled: !!taskId && !!session.groupRunId,
    refetchInterval: 5000,
  })
  const run = data?.items.find((gr) => gr.id === session.groupRunId)
  const working = run?.status === 'running'
  const act = useMutation({
    mutationFn: async (text: string) => {
      if (!run) return
      if (working) await api.addTaskNote(taskId, text.trim())
      else await api.startGroupRun(taskId, { groupId: run.groupId, repo: run.repo, prompt: text.trim() })
    },
    onSuccess: (_, text) => {
      // What was typed while it was sent is not what was sent: keep it.
      setDraft((current) => (current === text ? null : current))
      void qc.invalidateQueries({ queryKey: ['task-group-runs', taskId] })
      if (working) setAdded(true)
      else navigate(`/tasks/${taskId}`)
    },
  })
  // While a plan waits, PlanDiscussionBanner takes the reply to the decision.
  if (!run || (working && run.gateId)) return null
  return (
    <div className="shrink-0 border-b border-line bg-panel/40 px-3 py-1.5 text-sm">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <Users className="h-3.5 w-3.5 shrink-0 text-muted" />
        <span className="text-muted">{working ? t('session.leadWorking') : t('session.leadEnded', { status: t(`groupRun.status.${run.status}`) })}</span>
        <Link to={`/tasks/${taskId}`} className="text-muted underline-offset-2 hover:text-fg hover:underline">
          {t('session.openTask')}
        </Link>
        {added && working && <span className="text-muted">· {t('session.noteAdded')}</span>}
        {lastReply && draft === null && (
          <button
            className="ml-auto text-accent2 hover:underline"
            title={working ? t('session.addAsNoteHint') : t('session.startAgainHint')}
            onClick={() => setDraft(lastReply)}
          >
            {working ? t('session.addAsNote') : t('session.startAgain')}
          </button>
        )}
      </div>
      {draft !== null && (
        <div className="mt-2 space-y-2">
          <Textarea value={draft} onChange={(e) => setDraft(e.target.value)} rows={5} />
          {act.error && <p className="text-sm text-err">{errorMessage(act.error)}</p>}
          <div className="flex justify-end gap-2">
            <Button size="sm" variant="ghost" onClick={() => setDraft(null)}>{t('common.cancel')}</Button>
            <Button size="sm" disabled={!draft.trim() || act.isPending} onClick={() => act.mutate(draft)}>
              {working ? t('session.addNote') : t('session.startAgainConfirm')}
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}

/** A reply split into a task: its first line names it, the rest says what to do. */
export function handoffOf(reply: string | undefined): { title: string; body: string } {
  const lines = (reply ?? '').trim().split('\n')
  const first = lines.findIndex((line) => line.trim() !== '')
  if (first < 0) return { title: '', body: '' }
  const title = lines[first].trim().replace(/^#+\s*/, '').replace(/^\*\*(.*)\*\*$/, '$1').replace(/^title:\s*/i, '').trim()
  return { title, body: lines.slice(first + 1).join('\n').trim() }
}

/**
 * Under a chat opened from a group's card: hands what was worked out to the
 * group as a new task. Once handed, the chat follows that run as its lead chat.
 */
export function HandOffBar({ session, lastReply }: { session: AgentSession; lastReply?: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const groupId = session.groupId ?? ''
  const [form, setForm] = useState<{ title: string; body: string; repo: string } | null>(null)
  const { data } = useQuery({ queryKey: ['group', groupId], queryFn: () => api.group(groupId), enabled: !!groupId })
  const hand = useMutation({
    mutationFn: (f: { title: string; body: string; repo: string }) =>
      api.handOffSession(session.id, { title: f.title.trim(), body: f.body.trim(), repo: f.repo.trim() || undefined }),
    onSuccess: () => {
      setForm(null)
      void qc.invalidateQueries({ queryKey: ['session', session.id] })
    },
  })
  return (
    <div className="shrink-0 border-b border-line bg-panel/40 px-3 py-1.5 text-sm">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <Users className="h-3.5 w-3.5 shrink-0 text-muted" />
        <span className="text-muted">{t('session.groupChat', { name: data?.group.name ?? '' })}</span>
        {form === null && (
          <button
            className="ml-auto text-accent2 hover:underline"
            title={t('session.handOffHint')}
            onClick={() => setForm({ ...handoffOf(lastReply), repo: session.repo ?? '' })}
          >
            {t('session.handOff')}
          </button>
        )}
      </div>
      {form !== null && (
        <div className="mt-2 space-y-2">
          <Input value={form.title} placeholder={t('session.handOffTitle')} onChange={(e) => setForm({ ...form, title: e.target.value })} />
          <Textarea value={form.body} placeholder={t('session.handOffBody')} onChange={(e) => setForm({ ...form, body: e.target.value })} rows={6} />
          <Input value={form.repo} placeholder={t('task.repoPlaceholder')} onChange={(e) => setForm({ ...form, repo: e.target.value })} />
          <p className="text-xs text-dim">{t('session.handOffHint')}</p>
          {hand.error && <p className="text-sm text-err">{errorMessage(hand.error)}</p>}
          <div className="flex justify-end gap-2">
            <Button size="sm" variant="ghost" onClick={() => setForm(null)}>{t('common.cancel')}</Button>
            <Button size="sm" disabled={!form.title.trim() || hand.isPending} onClick={() => hand.mutate(form)}>
              {t('session.handOffConfirm')}
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}

// resolutionText shows a recorded plan decision: approved, approved with a
// note, or the changes asked for.
export function resolutionText(resolution: string | undefined, t: (key: string) => string): string {
  const [first, ...rest] = (resolution ?? '').trim().split('\n')
  if (first.trim().toLowerCase() !== 'approved') return resolution ?? ''
  const note = rest.join('\n').trim()
  return note ? `${t('task.approved')} · ${note}` : t('task.approved')
}

/**
 * One decision. A plan to confirm (its only option is "approved") is approved,
 * optionally with a note, sent back with what to change, or talked through
 * with the lead first; any other gate is simply resolved.
 */
function GateItem({ gate, busy, onResolve, onDiscuss, discussing, initialNote }: {
  gate: DecisionGate
  busy: boolean
  onResolve: (resolution: string) => void
  onDiscuss?: () => void
  discussing?: boolean
  initialNote?: string
}) {
  const { t } = useI18n()
  const [changes, setChanges] = useState(initialNote ?? '')
  const confirm = gate.options?.length === 1 && gate.options[0] === 'approved'
  if (gate.status !== 'open') {
    return (
      <div className="flex items-start justify-between gap-2 text-xs text-dim">
        <span className="line-clamp-2 whitespace-pre-wrap">{gate.question}</span>
        <span className="shrink-0">{resolutionText(gate.resolution, t)}</span>
      </div>
    )
  }
  if (!confirm) {
    return (
      <div className="flex items-center justify-between gap-2 text-xs">
        <Markdown className="text-warn">{gate.question}</Markdown>
        <Button size="sm" variant="ghost" disabled={busy} onClick={() => onResolve('resolved')}>{t('task.resolve')}</Button>
      </div>
    )
  }
  return (
    <div className="text-sm">
      <div className="max-h-[28rem] overflow-y-auto"><Markdown>{gate.question}</Markdown></div>
      <Textarea
        value={changes}
        onChange={(e) => setChanges(e.target.value)}
        rows={2}
        placeholder={t('task.decisionHint')}
        className="mt-2"
      />
      <div className="mt-2 flex flex-wrap items-center justify-end gap-2">
        {onDiscuss && (
          <Button size="sm" variant="ghost" className="mr-auto" disabled={discussing} title={t('task.discussHint')} onClick={onDiscuss}>
            <MessagesSquare className="h-3.5 w-3.5" /> {t('task.discuss')}
          </Button>
        )}
        <Button
          size="sm"
          variant="ghost"
          disabled={busy || !changes.trim()}
          title={t('task.sendBackHint')}
          onClick={() => onResolve(changes.trim())}
        >
          {t('task.sendBack')}
        </Button>
        {/* Text typed before approving travels with the approval as a note
            the members follow, instead of being dropped. */}
        <Button
          size="sm"
          variant="primary"
          disabled={busy}
          onClick={() => onResolve(changes.trim() ? `approved\n${changes.trim()}` : 'approved')}
        >
          {changes.trim() ? t('task.approveWithNote') : t('task.approve')}
        </Button>
      </div>
    </div>
  )
}
