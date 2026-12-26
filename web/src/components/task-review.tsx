import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CircleCheck } from 'lucide-react'
import { api, type Run, type Task } from '../lib/api'
import { useAgentName } from '../lib/agent-label'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { Ago } from './ago'
import { RunDiffButton } from './task-diff-panel'
import { Button } from './ui/button'
import { Textarea } from './ui/textarea'

/**
 * Work that ended well and waits for a person: see what changed, then close
 * the task or say what to change, which its agent takes on in the same session.
 */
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
  const accept = useMutation({ mutationFn: () => api.patchTask(task.id, 'done'), onSuccess: refresh })
  const sendBack = useMutation({
    mutationFn: () => api.commentAndStart(task.id, note.trim(), false, worker),
    onSuccess: () => {
      setNote('')
      refresh()
    },
  })
  // A group's work that could not be pushed is finished all the same.
  if (task.execution?.state !== 'to_review' && task.execution?.reason !== 'unpublished') return null
  const busy = accept.isPending || sendBack.isPending
  const error = accept.error ?? sendBack.error
  const agent = agentName(worker)
  return (
    <section aria-label={t('execution.to_review')} className="mt-5 rounded-lg border border-ok/40 bg-ok/5 p-4">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="flex items-center gap-1.5 text-base font-semibold text-ok">
          <CircleCheck className="h-4 w-4" />
          {t('execution.to_review')}
        </h2>
        <span className="text-sm text-muted"><Ago at={task.execution.since} /></span>
        {changed && <span className="ml-auto"><RunDiffButton taskId={task.id} run={changed} /></span>}
      </div>
      <p className="mt-0.5 text-sm text-muted">{t('review.hint', { agent })}</p>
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
        {/* A note is for the agent; closing the task would drop it. */}
        <Button size="sm" variant="primary" disabled={busy || Boolean(note.trim())} onClick={() => accept.mutate()}>{t('task.markDone')}</Button>
      </div>
    </section>
  )
}
