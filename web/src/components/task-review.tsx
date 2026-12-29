import { useEffect, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CircleCheck } from 'lucide-react'
import { api, type AttentionItem, type Run, type Task } from '../lib/api'
import { useAgentName } from '../lib/agent-label'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { isPlainKey } from '../lib/list-keys'
import { useMarkDone } from '../lib/mark-done'
import { nextReview } from '../lib/review-queue'
import { showToast } from '../lib/toast'
import { useWorkspace } from '../lib/workspace'
import { cn } from '../lib/utils'
import { Ago } from './ago'
import { RunDiffButton } from './task-diff-panel'
import { Button } from './ui/button'
import { Kbd } from './ui/kbd'
import { Textarea } from './ui/textarea'

/**
 * Work that ended well and waits for a person: see what changed, then close
 * the task or say what to change, which its agent takes on in the same session.
 */
/**
 * Whether the task's work waits for a person to close it or send it back: it ended well, a
 * group's work could not be pushed, or the agent skipped the task or handed it back.
 */
export function awaitsReview(task: Task): boolean {
  const execution = task.execution
  return execution?.state === 'to_review' || execution?.state === 'skipped' || execution?.reason === 'handed_back' || execution?.reason === 'unpublished'
}

export function TaskReview({ task, runs }: { task: Task; runs: Run[] }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const agentName = useAgentName()
  const [note, setNote] = useState('')
  const refresh = () => {
    for (const key of ['task', 'drawer-task', 'task-activity']) void qc.invalidateQueries({ queryKey: [key, task.id] })
    for (const key of ['tasks', 'attention']) void qc.invalidateQueries({ queryKey: [key] })
  }
  const changes = runs
    .filter((run) => run.status === 'succeeded' && run.diffStat)
    .sort((a, b) => b.createdAt.localeCompare(a.createdAt))
  const changed = changes[0]
  // A group works in one folder, so its lead's summary reports the changes
  // too; what to change goes back to a member who made them.
  const made = (task.assigneeGroupId && changes.find((run) => run.role === 'implementer')) || changed
  const worker = made?.agentId || task.assigneeAgentId || task.execution?.agentId || ''
  const navigate = useNavigate()
  const { setWorkspaceId } = useWorkspace()
  // Opened from Needs you, one review leads to the next, and the last one back.
  const queued = Boolean((useLocation().state as { review?: boolean } | null)?.review)
  const goOn = () => {
    if (!queued) return
    const next = nextReview(qc.getQueryData<{ items: AttentionItem[] }>(['attention', 'all', 'mine'])?.items ?? [], task.id)
    if (next) setWorkspaceId(next.workspaceId)
    navigate(next ? `/tasks/${next.taskId}` : '/needs-you', { replace: true, state: { review: true } })
  }
  const accept = useMarkDone()
  const sendBack = useMutation({
    mutationFn: () => api.commentAndStart(task.id, note.trim(), false, worker),
    onSuccess: () => {
      setNote('')
      refresh()
      showToast({ text: t('toast.sentBack', { title: task.title }) })
      goOn()
    },
  })
  // A group's work that could not be pushed is finished all the same.
  const state = task.execution?.state
  const handedBack = task.execution?.reason === 'handed_back'
  const waiting = awaitsReview(task)
  const busy = accept.isPending || sendBack.isPending
  // A note is for the agent; closing the task would drop it.
  const acceptable = waiting && !busy && !note.trim()
  const done = () => accept.mutate(task, { onSuccess: goOn })
  const onKey = useRef<(e: KeyboardEvent) => void>(() => {})
  onKey.current = (e) => {
    if (e.key !== 'e' || e.repeat || !queued || !acceptable || !isPlainKey(e)) return
    e.preventDefault()
    done()
  }
  useEffect(() => {
    const listen = (e: KeyboardEvent) => onKey.current(e)
    window.addEventListener('keydown', listen)
    return () => window.removeEventListener('keydown', listen)
  }, [])
  if (!waiting) return null
  const error = accept.error ?? sendBack.error
  const agent = agentName(worker)
  const heading = handedBack ? t('attention.handed_back') : t(state === 'skipped' ? 'execution.skipped' : 'execution.to_review')
  const tone = handedBack ? 'border-warn/40 bg-warn/5' : state === 'skipped' ? 'border-line bg-panel' : 'border-ok/40 bg-ok/5'
  const said = task.execution?.note
  return (
    <section aria-label={heading} className={cn('mt-5 rounded-lg border p-4', tone)}>
      <div className="flex flex-wrap items-center gap-2">
        <h2 className={cn('flex items-center gap-1.5 text-base font-semibold', handedBack ? 'text-warn' : state === 'skipped' ? 'text-muted' : 'text-ok')}>
          <CircleCheck className="h-4 w-4" />
          {heading}
        </h2>
        {task.execution && <span className="text-sm text-muted"><Ago at={task.execution.since} /></span>}
        {changed && <span className="ml-auto"><RunDiffButton taskId={task.id} run={changed} /></span>}
      </div>
      <p className="mt-0.5 text-sm text-muted">{said ? t('review.agentSaid', { agent: agentName(task.execution?.agentId || worker), reason: said }) : t('review.hint', { agent })}</p>
      <Textarea
        value={note}
        onChange={(e) => setNote(e.target.value)}
        rows={2}
        aria-label={t('review.note')}
        placeholder={t('review.note')}
        className="mt-3"
      />
      {error && <p role="alert" className="mt-1 text-sm text-err">{errorMessage(error)}</p>}
      <div className="mt-2 flex justify-end gap-2">
        <Button size="sm" disabled={busy || !note.trim()} onClick={() => sendBack.mutate()}>{t('task.sendBack')}</Button>
        <Button size="sm" variant="primary" disabled={!acceptable} onClick={done}>
          {t('task.markDone')} {queued && <Kbd>E</Kbd>}
        </Button>
      </div>
    </section>
  )
}
