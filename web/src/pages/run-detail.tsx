import { useState, type ReactNode } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, ChevronRight, Zap } from 'lucide-react'
import { api, type TimelineRow } from '../lib/api'
import { waitText } from '../lib/wait'
import { formatDate, useI18n } from '../lib/i18n'
import { runTitle, takesMessages, useAutomationName } from '../lib/run'
import { errorMessage } from '../lib/errors'
import { cn, readableWorkId, refId } from '../lib/utils'
import { Composer } from '../components/composer'
import { CopyButton } from '../components/copy-button'
import { Button } from '../components/ui/button'
import { StatusBadge, clock, statusLabel } from '../components/status'
import { AgentName } from '../components/agent-name'
import { Markdown } from '../components/markdown'
import { RunFailure } from '../components/run-failure'
import { failureOf } from '../lib/failure'
import { RunTimeline } from '../components/run-timeline'
import { SourceName, sourceOf } from '../components/source'

export default function RunDetailPage() {
  const { t } = useI18n()
  const { id = '' } = useParams()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [message, setMessage] = useState('')
  const tell = useMutation({
    mutationFn: () => api.messageRun(id, message.trim()),
    onSuccess: () => setMessage(''),
  })

  const { data: run, error } = useQuery({
    queryKey: ['run', id],
    queryFn: () => api.run(id),
    refetchInterval: 2000,
  })

  const cancel = useMutation({
    mutationFn: () => api.cancelRun(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['run', id] }),
  })
  const retry = useMutation({
    mutationFn: () => api.retryRun(id),
    onSuccess: (run) => {
      qc.invalidateQueries({ queryKey: ['run', id] })
      navigate(`/runs/${run.id}`)
    },
  })
  const automationName = useAutomationName(run ? [run] : [])
  const automation = run && automationName(run)
  const { data: machines } = useQuery({ queryKey: ['machines'], queryFn: () => api.machines() })
  const machineName = (mid: string) => machines?.items.find((m) => m.id === mid)?.name ?? refId(mid, 10)
  const terminal = run ? ['succeeded', 'failed', 'cancelled'].includes(run.status) : false
  const { data: timeline } = useQuery({
    // A run that just ended is read once more, for its last rows.
    queryKey: ['run-timeline', id, terminal],
    queryFn: () => api.runTimeline(id, 2000),
    // The plane draws the rows; a live run is read again each second. The plane
    // marks a run ended before it records the end, so an ended one is read a few
    // times more until the end shows.
    refetchInterval: (query) => {
      if (!run) return false
      if (!terminal) return 1000
      return ended(query.state.data?.rows ?? []) || query.state.dataUpdateCount > 5 ? false : 1000
    },
  })
  const rows = timeline?.rows ?? []
  const result = timeline?.result ?? ''
  const retried = rows.findLast((row) => row.kind === 'event' && row.event.type === 'run.retry_scheduled')
  const retryReason = failureOf(t, String((retried?.kind === 'event' && retried.event.payload?.code) || ''))?.title

  return (
    <div className="mx-auto max-w-[1180px] px-6 py-5">
      <Link to="/runs" className="inline-flex items-center gap-1 text-sm text-muted hover:text-fg">
        <ArrowLeft className="h-3.5 w-3.5" /> {t('page.runs')}
      </Link>

      <div className="mt-3 flex items-start justify-between">
        <div className="min-w-0">
          <div className="flex items-center gap-3">
            <h1 className="truncate text-lg font-medium text-fg">{run ? runTitle(run) : '…'}</h1>
            {run && <StatusBadge status={run.status} />}
          </div>
          <p className="mt-1 text-sm text-muted">
            {run?.repo || t('runs.noRepository')} · {run?.branch || t('runs.noBranch')}
          </p>
          {automation && (
            <p className="mt-1 flex items-center gap-1 text-sm text-muted">
              <Zap aria-hidden className="h-3 w-3 shrink-0" /> <span className="truncate">{automation}</span>
            </p>
          )}
          {run?.taskId && (
            <Link
              to={`/tasks/${run.taskId}`}
              className="mt-1 inline-block text-sm text-accent2 hover:underline"
            >
              {t('runs.taskLink')}
            </Link>
          )}
          {run?.variantOf && (
            <Link to={`/runs/${run.variantOf}`} className="ml-3 mt-1 inline-block text-sm text-accent2 hover:underline first:ml-0">
              {t('runs.originRun')}
            </Link>
          )}
        </div>
        <div className="flex shrink-0 gap-2">
          {!terminal && (
            <Button variant="danger" size="sm" onClick={() => cancel.mutate()} disabled={cancel.isPending}>
              {t('runs.cancelRun')}
            </Button>
          )}
          {run && (run.status === 'failed' || run.status === 'cancelled') && (
            <Button size="sm" onClick={() => retry.mutate()} disabled={retry.isPending}>
              {t('runs.retryRun')}
            </Button>
          )}
        </div>
      </div>

      {error && <p className="mt-4 text-sm text-err">{String(error.message)}</p>}

      {run?.status === 'queued' && run.retryAt && (
        <div className="mt-4 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-warn/30 bg-warn/10 px-3 py-2">
          <p className="text-sm text-warn">
            {t('runs.retryWaiting', { count: run.retries ?? 1, time: clock(run.retryAt) })}
            {retryReason && ` ${t('runs.retryReason', { reason: retryReason })}`}
          </p>
          <Button size="sm" onClick={() => retry.mutate()} disabled={retry.isPending}>
            {t('runs.retryNow')}
          </Button>
        </div>
      )}

      {run?.status === 'queued' && run.waitingFor && (
        <p className="mt-4 rounded-lg border border-warn/30 bg-warn/10 px-3 py-2 text-sm text-warn">{waitText(t, run.waitingFor)}</p>
      )}

      <div className="mt-5 grid grid-cols-[minmax(0,1fr)_280px] gap-5">
        <div className="min-w-0 space-y-4">
          {run?.status === 'failed' && <RunFailure code={run.errorCode} message={run.errorMessage} />}
          {run?.prompt && (
            <Fold title={t('runs.prompt')}>
              <div className="p-3">
                <Markdown>{run.prompt}</Markdown>
              </div>
            </Fold>
          )}
          {terminal && result && (
            <Fold title={t('runs.result')} open>
              <div className="p-3">
                <Markdown>{result}</Markdown>
                <div className="mt-1 flex justify-end">
                  <CopyButton text={result} title={t('common.copy')} />
                </div>
              </div>
            </Fold>
          )}
          <Fold title={t('runs.timeline')} aside={t('runs.timelineOrder')} open>
            {run?.detailsClearedAt && <p className="border-b border-line px-3 py-2 text-xs text-muted">{t('runs.detailsCleared', { date: formatDate(run.detailsClearedAt) })}</p>}
            {timeline?.hasMore && <p className="border-b border-line px-3 py-2 text-xs text-muted">{t('runs.timelineTruncated')}</p>}
            <RunTimeline rows={rows} live={!terminal} machineName={machineName} />
          </Fold>
          {takesMessages(run?.status) && (
            <div>
              {tell.error && <p role="alert" className="px-1 pb-1 text-xs text-err">{errorMessage(tell.error)}</p>}
              <Composer
                value={message}
                onChange={setMessage}
                onSubmit={() => tell.mutate()}
                canSend={Boolean(message.trim())}
                sending={tell.isPending}
                minRows={1}
                placeholder={t('session.tellPlaceholder')}
                sendTitle={t('session.send')}
              />
            </div>
          )}
        </div>

        <aside className="space-y-4">
          <div className="rounded-lg border border-line bg-panel/40 p-3">
            <h2 className="text-xs font-medium uppercase tracking-wider text-muted">
              {t('runs.metaRun')}
            </h2>
            <dl className="mt-2 space-y-2 text-sm">
              <Meta label={t('common.status')} value={run ? statusLabel(t, run.status) : '—'} />
              <Meta label={t('common.agent')} value={run?.agentId ? <AgentName id={run.agentId} /> : '—'} />
              {run?.guestName && <Meta label={t('guests.startedBy')} value={t('guests.named', { name: run.guestName })} />}
              <Meta
                label={t('runs.colMachine')}
                value={run?.machineId ? machineName(run.machineId) : '—'}
              />
              <Meta label={t('runs.attempt')} value={String(run?.attempt ?? 0)} />
              <Meta label={t('runs.priority')} value={String(run?.priority ?? 0)} />
              <Meta label={t('runs.id')} value={run ? <span title={run.id}>…{run.id.slice(-8)}</span> : '—'} mono />
            </dl>
          </div>

          {(run?.inputTokens ?? 0) + (run?.outputTokens ?? 0) > 0 && (
            <div className="rounded-lg border border-line bg-panel/40 p-3">
              <h2 className="text-xs font-medium uppercase tracking-wider text-muted">
                {t('runs.usage')}
              </h2>
              <dl className="mt-2 space-y-2 text-sm">
                <Meta label={t('runs.model')} value={run?.model ?? '—'} />
                <Meta label={t('runs.tokensIn')} value={String(run?.inputTokens ?? 0)} />
                <Meta
                  label={t('runs.tokensOut')}
                  value={`${run?.usageEstimated ? '~' : ''}${run?.outputTokens ?? 0}`}
                />
                <Meta
                  label={t('runs.cache')}
                  value={`${run?.cacheReadTokens ?? 0} / ${run?.cacheWriteTokens ?? 0}${
                    run?.usageEstimated ? ` (${t('runs.estimated')})` : ''
                  }`}
                />
              </dl>
            </div>
          )}

          <div className="rounded-lg border border-line bg-panel/40 p-3">
            <h2 className="text-xs font-medium uppercase tracking-wider text-muted">
              {t('common.source')}
            </h2>
            <dl className="mt-2 space-y-2 text-sm">
              <Meta label={t('meta.provider')} value={run ? <SourceName source={sourceOf(run.work)} /> : '—'} />
              {run && readableWorkId(run.work.id) && (
                <Meta
                  label={t(run.work.type === 'pull_request' ? 'runs.prNumber' : run.work.type === 'issue' ? 'runs.issueNumber' : 'meta.id')}
                  value={readableWorkId(run.work.id)}
                  mono
                />
              )}
              {run?.work.url && (
                <div className="flex justify-between gap-3">
                  <dt className="text-muted">{t('meta.link')}</dt>
                  <dd className="truncate text-right">
                    <a
                      href={run.work.url}
                      target="_blank"
                      rel="noreferrer"
                      className="text-accent2 hover:underline"
                    >
                      {t('meta.openLink')}
                    </a>
                  </dd>
                </div>
              )}
            </dl>
          </div>
        </aside>
      </div>
    </div>
  )
}

/** Whether the timeline shows the run's end. */
function ended(rows: TimelineRow[]) {
  return rows.some((row) => row.kind === 'event' && (row.event.type === 'run.finished' || row.event.type === 'run.cancelled'))
}

/** A part of the run that folds away under its title. */
function Fold({ title, aside, open, children }: { title: string; aside?: string; open?: boolean; children: ReactNode }) {
  return (
    <details open={open} className="group/fold overflow-hidden rounded-lg border border-line">
      <summary className="flex cursor-pointer list-none items-center gap-1.5 bg-panel/60 px-3 py-2 group-open/fold:border-b group-open/fold:border-line">
        <ChevronRight aria-hidden className="h-3.5 w-3.5 shrink-0 text-muted transition-transform group-open/fold:rotate-90" />
        <span className="text-sm font-medium text-fg">{title}</span>
        {aside && <span className="ml-auto text-xs text-muted">{aside}</span>}
      </summary>
      {children}
    </details>
  )
}

function Meta({ label, value, mono }: { label: string; value: ReactNode; mono?: boolean }) {
  return (
    <div className="flex justify-between gap-3">
      <dt className="text-muted">{label}</dt>
      <dd className={cn('truncate text-right text-fg/90', mono && 'font-mono text-sm')}>{value}</dd>
    </div>
  )
}
