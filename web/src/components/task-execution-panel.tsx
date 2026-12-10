import { useEffect, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { GitBranch, MessageSquare, MessagesSquare, ShieldAlert, ShieldQuestion } from 'lucide-react'
import { api, type DecisionGate, type Run } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Markdown } from './markdown'
import { stepLabel } from './status'
import { cn } from '../lib/utils'
import { Button } from './ui/button'
import { Input } from './ui/input'

export function TaskExecutionPanel({ taskId, runs, executionState }: { taskId: string; runs: Run[]; executionState?: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [gateQuestion, setGateQuestion] = useState('')
  const [annotationFile, setAnnotationFile] = useState('')
  const [annotationLine, setAnnotationLine] = useState(1)
  const [annotationBody, setAnnotationBody] = useState('')
  const [messageBody, setMessageBody] = useState('')
  const [targetRun, setTargetRun] = useState('')
  const [checkpoint, setCheckpoint] = useState('')
  const [workspaceStatus, setWorkspaceStatus] = useState('in-progress')

  const { data: dispatchesData } = useQuery({
    queryKey: ['task-dispatches', taskId],
    queryFn: () => api.listDispatches(taskId),
    refetchInterval: 4000,
  })
  const { data: gatesData } = useQuery({
    queryKey: ['task-gates', taskId],
    queryFn: () => api.listGates(taskId),
    refetchInterval: 4000,
  })
  const { data: annotationsData } = useQuery({
    queryKey: ['task-annotations', taskId],
    queryFn: () => api.listAnnotations(taskId),
    refetchInterval: 4000,
  })
  const { data: worktreesData } = useQuery({ 
    queryKey: ['task-worktrees', taskId],
    queryFn: () => api.worktrees({ taskId }),
    refetchInterval: 4000,
  })
  const { data: messagesData } = useQuery({
    queryKey: ['task-messages', taskId],
    queryFn: () => api.taskMessages(taskId),
    refetchInterval: 4000,
  })
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ['task-dispatches', taskId] })
    void qc.invalidateQueries({ queryKey: ['task-gates', taskId] })
    void qc.invalidateQueries({ queryKey: ['task-annotations', taskId] })
    void qc.invalidateQueries({ queryKey: ['task-messages', taskId] })
    void qc.invalidateQueries({ queryKey: ['task-worktrees', taskId] })
    void qc.invalidateQueries({ queryKey: ['task', taskId] })
  }
  const createGate = useMutation({
    mutationFn: () => api.createGate(taskId, { question: gateQuestion }),
    onSuccess: () => { setGateQuestion(''); refresh() },
  })
  const resolveGate = useMutation({
    mutationFn: ({ id, resolution }: { id: string; resolution: string }) => api.resolveGate(id, resolution),
    onSuccess: refresh,
  })
  const createAnnotation = useMutation({
    mutationFn: () =>
      api.createAnnotation(taskId, {
        runId: targetRun || undefined,
        filePath: annotationFile,
        line: annotationLine,
        body: annotationBody,
      }),
    onSuccess: () => { setAnnotationBody(''); refresh() },
  })
  const sendAnnotations = useMutation({
    mutationFn: () => api.sendAnnotations(taskId, { runId: targetRun || undefined }),
    onSuccess: refresh,
  })
  const saveCheckpoint = useMutation({
    mutationFn: (id: string) => api.setWorktreeCheckpoint(id, { comment: checkpoint, workspaceStatus }),
    onSuccess: refresh,
  })
  const archiveWorktree = useMutation({
    mutationFn: (id: string) => api.archiveWorktree(id),
    onSuccess: refresh,
  })
  const cleanupWorktree = useMutation({
    mutationFn: (id: string) => api.cleanupWorktree(id),
    onSuccess: refresh,
  })
  const sendMessage = useMutation({
    mutationFn: () =>
      api.sendTaskMessage(taskId, {
        to: targetRun || '@all',
        type: 'status',
        body: messageBody,
        subject: messageBody.slice(0, 40),
      }),
    onSuccess: () => { setMessageBody(''); refresh() },
  })

  const dispatches = dispatchesData?.dispatches ?? []
  // Open decisions show at the top of the task; this keeps the record.
  const gates = (gatesData?.gates ?? []).filter((g) => g.status !== 'open')
  const annotations = annotationsData?.annotations ?? []
  const messages = messagesData?.messages ?? []
  const worktree = worktreesData?.worktrees?.[0]

  return (
    <div className="space-y-4">
      <div className="rounded-lg border border-line bg-panel/40 p-4">
        <h2 className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wider text-muted">
          <GitBranch className="h-3.5 w-3.5" />
          {t('task.execution')}
          {executionState && <span className="ml-auto normal-case tracking-normal text-accent2">{executionState}</span>}
        </h2>
        <div className="mt-2 space-y-1.5">
          {dispatches.map((d) => (
            <div key={d.id} className="flex items-center justify-between gap-2 rounded border border-line2 bg-panel px-2 py-1 text-[11px]">
              <span className="font-mono text-muted/70">{d.id.slice(-10)}</span>
              <span className="text-muted">#{d.attempt}</span>
              <span className={d.status === 'succeeded' ? 'text-ok' : d.status === 'failed' ? 'text-err' : 'text-muted'}>{stepLabel(t, d.status)}</span>
              <span className="truncate text-muted/60">{d.result}</span>
            </div>
          ))}
          {dispatches.length === 0 && <p className="text-[11px] text-muted/60">{t('task.noDispatches')}</p>}
        </div>
      </div>

      {worktree && (
        <div className="rounded-lg border border-line bg-panel/40 p-4">
          <h2 className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wider text-muted">
            <GitBranch className="h-3.5 w-3.5" />
            {t('task.worktree')}
            <span className="ml-auto normal-case tracking-normal text-accent2">{worktree.status}</span>
          </h2>
          <div className="mt-2 space-y-1 text-[11px]">
            <p className="truncate font-mono text-muted/70">{worktree.branch}</p>
            <p className="truncate font-mono text-muted/50">{worktree.path}</p>
            {worktree.checkpointComment && <p className="text-muted">{worktree.checkpointComment}</p>}
            <div className="mt-2 flex gap-1.5">
              <Input value={checkpoint} onChange={(e) => setCheckpoint(e.target.value)} placeholder={t('task.checkpointPlaceholder')} />
              <select value={workspaceStatus} onChange={(e) => setWorkspaceStatus(e.target.value)} className="rounded border border-line2 bg-panel px-1.5 py-0.5 text-[11px] text-muted">
                <option value="todo">{t('workspaceStatus.todo')}</option>
                <option value="in-progress">{t('workspaceStatus.inProgress')}</option>
                <option value="in-review">{t('workspaceStatus.inReview')}</option>
                <option value="completed">{t('workspaceStatus.completed')}</option>
              </select>
              <Button size="sm" variant="ghost" disabled={!checkpoint || saveCheckpoint.isPending} onClick={() => saveCheckpoint.mutate(worktree.id)}>{t('common.save')}</Button>
            </div>
            <div className="flex justify-end gap-1.5">
              <Button size="sm" variant="ghost" disabled={worktree.status === 'archived' || archiveWorktree.isPending} onClick={() => archiveWorktree.mutate(worktree.id)}>{t('task.archiveWorktree')}</Button>
              <Button size="sm" variant="ghost" disabled={worktree.status !== 'archived' || cleanupWorktree.isPending} onClick={() => cleanupWorktree.mutate(worktree.id)}>{t('task.cleanupWorktree')}</Button>
            </div>
          </div>
        </div>
      )}

      <div className="rounded-lg border border-line bg-panel/40 p-4">
        <h2 className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wider text-muted">
          <ShieldQuestion className="h-3.5 w-3.5" />
          {t('task.gates')}
        </h2>
        <div className="mt-2 space-y-1.5">
          {gates.map((g) => (
            <GateItem
              key={g.id}
              gate={g}
              busy={resolveGate.isPending}
              onResolve={(resolution) => resolveGate.mutate({ id: g.id, resolution })}
            />
          ))}
          <div className="mt-1.5 flex gap-2">
            <Input value={gateQuestion} onChange={(e) => setGateQuestion(e.target.value)} placeholder={t('task.gateQuestion')} />
            <Button size="sm" variant="ghost" disabled={!gateQuestion || createGate.isPending} onClick={() => createGate.mutate()}>
              {t('task.createGate')}
            </Button>
          </div>
        </div>
      </div>

      <div className="rounded-lg border border-line bg-panel/40 p-4">
        <h2 className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wider text-muted">
          <MessageSquare className="h-3.5 w-3.5" />
          {t('task.annotations')}
        </h2>
        <div className="mt-2 space-y-1.5">
          {annotations.map((a) => (
            <div key={a.id} className="flex items-center justify-between gap-2 text-[11px]">
              <span className="truncate font-mono text-muted/70">{a.filePath}:{a.line}</span>
              <span className={a.status === 'open' ? 'text-warn' : 'text-muted/50'}>{a.body}</span>
              {a.status === 'open' && (
                <Button size="sm" variant="ghost" onClick={() => api.resolveAnnotation(a.id).then(refresh)}>{t('task.resolve')}</Button>
              )}
            </div>
          ))}
          {annotations.length === 0 && <p className="text-[11px] text-muted/60">{t('task.noAnnotations')}</p>}
          <div className="mt-1.5 flex gap-1.5">
            <Input value={annotationFile} onChange={(e) => setAnnotationFile(e.target.value)} placeholder="path/file.tsx" />
            <Input type="number" value={annotationLine} onChange={(e) => setAnnotationLine(Number(e.target.value))} className="w-20" />
            <Input value={annotationBody} onChange={(e) => setAnnotationBody(e.target.value)} placeholder={t('task.annotationPlaceholder')} />
            <Button size="sm" variant="ghost" disabled={!annotationFile || !annotationBody} onClick={() => createAnnotation.mutate()}>{t('common.add')}</Button>
          </div>
          <div className="flex justify-end">
            <Button size="sm" variant="ghost" disabled={annotations.filter((a) => a.status === 'open').length === 0 || sendAnnotations.isPending} onClick={() => sendAnnotations.mutate()}>
              {t('task.sendReview')}
            </Button>
          </div>
        </div>
      </div>

      <div className="rounded-lg border border-line bg-panel/40 p-4">
        <div className="flex items-center justify-between">
          <h2 className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wider text-muted">
            <MessageSquare className="h-3.5 w-3.5" />
            {t('task.messages')}
          </h2>
          <select value={targetRun} onChange={(e) => setTargetRun(e.target.value)} className="rounded border border-line2 bg-panel px-1.5 py-0.5 text-[11px] text-muted">
            <option value="">{t('task.recipientAll')}</option>
            {runs.map((run) => (
              <option key={run.id} value={run.id}>{run.agentId || run.id.slice(-8)}</option>
            ))}
          </select>
        </div>
        <div className="mt-2 max-h-40 space-y-1 overflow-auto">
          {messages.map((m) => (
            <div key={m.id} className="rounded border border-line2 bg-panel px-2 py-1 text-[11px]">
              <span className="text-muted/60">{m.type} · {m.sender.slice(-8)} → {m.recipient.slice(-8)}</span>
              <p className="text-muted">{m.subject || m.body}</p>
            </div>
          ))}
        </div>
        <div className="mt-1.5 flex gap-2">
          <Input value={messageBody} onChange={(e) => setMessageBody(e.target.value)} placeholder={t('task.messagePlaceholder')} />
          <Button size="sm" variant="ghost" disabled={!messageBody || sendMessage.isPending} onClick={() => sendMessage.mutate()}>{t('task.sendMessage')}</Button>
        </div>
      </div>
    </div>
  )
}

/**
 * PendingDecision puts the task's open decisions above everything else. A
 * link ending in #decision scrolls to it and flashes it, so Needs you lands
 * on what it asks for.
 */
export function PendingDecision({ taskId }: { taskId: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { hash } = useLocation()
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
      <h2 className="flex items-center gap-1.5 text-[13px] font-semibold text-warn">
        <ShieldAlert className="h-4 w-4" />
        {t('task.pendingDecision')}
      </h2>
      <p className="mt-0.5 text-[11.5px] text-muted">{t('task.pendingDecisionHint')}</p>
      <div className="mt-3 space-y-2">
        {open.map((g) => (
          <GateItem
            key={g.id}
            gate={g}
            busy={resolve.isPending}
            onResolve={(resolution) => resolve.mutate({ id: g.id, resolution })}
            onDiscuss={discuss.canDiscuss(g.id) ? () => discuss.open(g.id) : undefined}
            discussing={discuss.pending}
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
 * PlanDecisionBar sits on a chat about a task while its plan waits for a
 * decision, so a person can decide where they discussed it. lastReply is the
 * agent's latest answer, which can fill the box as the changes to send back.
 */
export function PlanDecisionBar({ taskId, lastReply }: { taskId: string; lastReply?: string }) {
  const { t } = useI18n()
  const { data } = useQuery({
    queryKey: ['task-gates', taskId],
    queryFn: () => api.listGates(taskId),
    refetchInterval: 4000,
  })
  const resolve = useResolveGate(taskId)
  const open = (data?.gates ?? []).filter((g) => g.status === 'open' && g.options?.length === 1 && g.options[0] === 'approved')
  if (open.length === 0) return null
  return (
    <div className="mt-2 space-y-2 rounded-lg border border-warn/60 bg-warn/5 p-3">
      <p className="flex items-center gap-1.5 text-[12px] font-semibold text-warn">
        <ShieldAlert className="h-3.5 w-3.5" />
        {t('session.planDecision')}
      </p>
      {open.map((g) => (
        <GateItem
          key={g.id}
          gate={g}
          compact
          lastReply={lastReply}
          busy={resolve.isPending}
          onResolve={(resolution) => resolve.mutate({ id: g.id, resolution })}
        />
      ))}
    </div>
  )
}

// resolutionText shows a recorded plan decision: approved, approved with a
// note, or the changes asked for.
function resolutionText(resolution: string | undefined, t: (key: string) => string): string {
  const [first, ...rest] = (resolution ?? '').trim().split('\n')
  if (first.trim().toLowerCase() !== 'approved') return resolution ?? ''
  const note = rest.join('\n').trim()
  return note ? `${t('task.approved')} · ${note}` : t('task.approved')
}

/**
 * One decision. A plan to confirm (its only option is "approved") is approved,
 * optionally with a note, sent back with what to change, or talked through
 * with the lead first; any other gate is simply resolved. compact folds the
 * plan away, for a page that already shows the discussion.
 */
function GateItem({ gate, busy, onResolve, onDiscuss, discussing, compact, lastReply }: {
  gate: DecisionGate
  busy: boolean
  onResolve: (resolution: string) => void
  onDiscuss?: () => void
  discussing?: boolean
  compact?: boolean
  lastReply?: string
}) {
  const { t } = useI18n()
  const [changes, setChanges] = useState('')
  const confirm = gate.options?.length === 1 && gate.options[0] === 'approved'
  if (gate.status !== 'open') {
    return (
      <div className="flex items-start justify-between gap-2 text-[11px] text-muted/60">
        <span className="line-clamp-2 whitespace-pre-wrap">{gate.question}</span>
        <span className="shrink-0">{resolutionText(gate.resolution, t)}</span>
      </div>
    )
  }
  if (!confirm) {
    return (
      <div className="flex items-center justify-between gap-2 text-[11px]">
        <Markdown className="text-warn">{gate.question}</Markdown>
        <Button size="sm" variant="ghost" disabled={busy} onClick={() => onResolve('resolved')}>{t('task.resolve')}</Button>
      </div>
    )
  }
  return (
    <div className="rounded border border-warn/40 p-2 text-[11.5px]">
      {compact ? (
        <details>
          <summary className="cursor-pointer text-[11.5px] text-muted hover:text-fg">{t('session.showPlan')}</summary>
          <div className="mt-1 max-h-[20rem] overflow-y-auto"><Markdown>{gate.question}</Markdown></div>
        </details>
      ) : (
        <div className="max-h-[28rem] overflow-y-auto"><Markdown>{gate.question}</Markdown></div>
      )}
      <textarea
        value={changes}
        onChange={(e) => setChanges(e.target.value)}
        rows={2}
        placeholder={t('task.decisionHint')}
        className="mt-2 w-full rounded-md border border-line2 bg-panel px-2 py-1.5 text-[12px] text-fg placeholder:text-muted/60 focus:outline-none focus:ring-1 focus:ring-accent2"
      />
      <div className="mt-2 flex flex-wrap items-center justify-end gap-2">
        {onDiscuss && (
          <Button size="sm" variant="ghost" className="mr-auto" disabled={discussing} title={t('task.discussHint')} onClick={onDiscuss}>
            <MessagesSquare className="h-3.5 w-3.5" /> {t('task.discuss')}
          </Button>
        )}
        {lastReply && (
          <Button size="sm" variant="ghost" className="mr-auto" onClick={() => setChanges(lastReply)}>
            {t('session.fillFromReply')}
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
