import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { GitMerge } from 'lucide-react'
import { api, type MergeStatus, type Task } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Markdown } from './markdown'
import { Button } from './ui/button'
import { Dialog, DialogContent } from './ui/dialog'

const ACTIVE = ['queued', 'leased', 'preparing', 'running', 'waiting_approval', 'finalizing']

/** What stands in the way of merging, worst first; nothing when all is well. */
function concerns(status: MergeStatus): { key: string; detail?: string; stops?: boolean }[] {
  const out: { key: string; detail?: string; stops?: boolean }[] = []
  if (status.merge === 'conflict') out.push({ key: 'merge.conflict', detail: status.base, stops: true })
  if (status.merge === 'behind') out.push({ key: 'merge.behind', detail: status.base })
  if (status.merge === 'blocked') out.push({ key: 'merge.blocked' })
  if (status.merge === 'unknown') out.push({ key: 'merge.computing' })
  if (status.checks === 'failing') out.push({ key: 'merge.checksFailing', detail: status.failedChecks.join(', ') })
  if (status.checks === 'pending') out.push({ key: 'merge.checksPending' })
  if (status.checks === 'unknown') out.push({ key: 'merge.checksUnknown' })
  if (status.review === 'changes_requested') out.push({ key: 'merge.changesRequested' })
  if (status.review === 'review_required') out.push({ key: 'merge.reviewRequired' })
  return out
}

/** A pull request's readiness, and the person's button to merge it. */
export function PullRequestPanel({ task }: { task: Task }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [confirming, setConfirming] = useState(false)
  const [method, setMethod] = useState('')
  const open = !['merged', 'closed'].includes(task.platformState ?? '')
  const { data: status, error } = useQuery({
    queryKey: ['merge', task.id],
    queryFn: () => api.mergeStatus(task.id),
    enabled: open,
    refetchInterval: (query) => (query.state.data?.merge === 'unknown' ? 5000 : 20000),
  })
  const refresh = () => {
    for (const key of ['merge', 'task', 'drawer-task']) qc.invalidateQueries({ queryKey: [key, task.id] })
    qc.invalidateQueries({ queryKey: ['tasks'] })
  }
  const check = useMutation({ mutationFn: () => api.checkPullRequest(task.id), onSettled: refresh })
  const ready = useMutation({ mutationFn: () => api.markPullRequestReady(task.id), onSettled: refresh })
  const merge = useMutation({
    mutationFn: (head: string) => api.mergePullRequest(task.id, { headSha: head, method: method || status?.methods[0] || '' }),
    onSuccess: () => setConfirming(false),
    onSettled: refresh,
  })
  if (!open) return null
  const problems = status ? concerns(status) : []
  const stopped = problems.some((p) => p.stops)
  const checking = check.isPending || Boolean(status?.check && ACTIVE.includes(status.check.status))
  const assigned = Boolean(task.assigneeAgentId || task.assigneeGroupId)
  const failure = error ?? check.error ?? ready.error

  return (
    <section className="rounded-lg border border-line p-3">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="mr-auto text-[12px] font-medium">{t('merge.title')}</h3>
        <Button
          size="sm"
          variant="ghost"
          disabled={!status || checking || !assigned || (task.activeRuns ?? 0) > 0}
          title={assigned ? undefined : t('merge.assignFirst')}
          onClick={() => check.mutate()}
        >
          {checking ? t('merge.checking') : t('merge.check')}
        </Button>
        {status?.state === 'draft' && (
          <Button size="sm" disabled={ready.isPending} onClick={() => ready.mutate()}>
            {t('merge.markReady')}
          </Button>
        )}
        {status?.state === 'open' && (
          <Button size="sm" variant="primary" disabled={stopped} onClick={() => { merge.reset(); setConfirming(true) }}>
            <GitMerge className="h-3.5 w-3.5" /> {t('merge.merge')}
          </Button>
        )}
      </div>
      {status && (
        <ul className="mt-2 space-y-1 text-[12px]">
          {status.state === 'draft' && <li className="text-muted">{t('merge.isDraft')}</li>}
          {problems.map((p) => (
            <li key={p.key} className={p.stops ? 'text-err' : 'text-warn'}>
              {t(p.key, { detail: p.detail ?? '' })}
            </li>
          ))}
          {problems.length === 0 && (
            <li className="text-ok">{t(status.checks === 'passing' ? 'merge.allGood' : 'merge.noChecks', { detail: status.base })}</li>
          )}
          {status.review === 'approved' && <li className="text-ok">{t('merge.approved')}</li>}
        </ul>
      )}
      {status?.check?.status === 'succeeded' && (
        <div className={cn('mt-2 border-t border-line pt-2 text-[12px]', status.check.stale && 'opacity-60')}>
          <Link to={`/runs/${status.check.runId}`} className="text-muted hover:text-fg">
            {t(status.check.ready ? 'merge.agentReady' : status.check.ready === false ? 'merge.agentNotReady' : 'merge.agentUnclear')}
            {status.check.stale && ` · ${t('merge.stale')}`}
          </Link>
          {status.check.report && <Markdown className="mt-1">{status.check.report}</Markdown>}
        </div>
      )}
      {status?.check && ['failed', 'cancelled'].includes(status.check.status) && (
        <Link to={`/runs/${status.check.runId}`} className="mt-2 block text-[12px] text-warn">{t('merge.checkFailed')}</Link>
      )}
      {failure && <p className="mt-2 text-[12px] text-err">{failure.message}</p>}

      {status && (
        <Dialog open={confirming} onOpenChange={setConfirming}>
          <DialogContent title={t('merge.confirmTitle', { number: task.workId, base: status.base })} description={task.title}>
            <div className="space-y-3 text-[12px]">
              {status.check?.ready === false && !status.check.stale && <p className="text-warn">{t('merge.agentNotReady')}</p>}
              {problems.map((p) => <p key={p.key} className="text-warn">{t(p.key, { detail: p.detail ?? '' })}</p>)}
              {status.automations.length > 0 && (
                <p className="rounded-md border border-warn/40 bg-warn/10 px-3 py-2 text-warn">
                  {t('merge.starts', { detail: status.automations.join(', ') })}
                </p>
              )}
              <label className="block text-muted">
                {t('merge.method')}
                <select
                  className="mt-1 h-8 w-full rounded-md border border-line2 bg-panel px-2 text-[13px] text-fg"
                  value={method || status.methods[0]}
                  onChange={(e) => setMethod(e.target.value)}
                >
                  {status.methods.map((m) => <option key={m} value={m}>{t(`merge.method.${m}`)}</option>)}
                </select>
              </label>
              {merge.error && <p className="text-err">{merge.error.message}</p>}
              <div className="flex justify-end gap-2">
                <Button variant="ghost" onClick={() => setConfirming(false)}>{t('common.cancel')}</Button>
                <Button variant="primary" disabled={stopped || merge.isPending} onClick={() => merge.mutate(status.headSha)}>
                  {t('merge.confirm')}
                </Button>
              </div>
            </div>
          </DialogContent>
        </Dialog>
      )}
    </section>
  )
}
