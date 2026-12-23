import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Check, Copy, GitCompare, Zap } from 'lucide-react'
import { api, type RunEvent } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { runTitle, useAutomationName } from '../lib/run'
import { cn, refId } from '../lib/utils'
import { Button } from '../components/ui/button'
import { useWorkspace } from '../lib/workspace'
import { Dialog, DialogContent, DialogTrigger } from '../components/ui/dialog'
import { StatusBadge, clock, statusLabel } from '../components/status'
import { useAgentName } from '../lib/agent-label'
import { AgentChecklist } from '../components/agent-checklist'
import { AgentName, AgentRuntimeIcon } from '../components/agent-name'
import { Markdown } from '../components/markdown'
import { RunTimeline, runResult } from '../components/run-timeline'
import { SourceName, sourceOf } from '../components/source'

export default function RunDetailPage() {
  const { t } = useI18n()
  const { id = '' } = useParams()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [events, setEvents] = useState<RunEvent[]>([])
  const [copied, setCopied] = useState(false)
  const [agents, setAgents] = useState(['claude', 'codex'])
  const agentName = useAgentName()
  const { workspaceId } = useWorkspace()
  const [compareOpen, setCompareOpen] = useState(false)

  const { data: run, error } = useQuery({
    queryKey: ['run', id],
    queryFn: () => api.run(id),
    refetchInterval: 2000,
  })
  const { data: agentsData } = useQuery({ queryKey: ['agents', workspaceId], queryFn: () => api.agents(workspaceId), enabled: compareOpen })
  const { data: variants } = useQuery({
    queryKey: ['variants', id],
    queryFn: () => api.runVariants(id),
    refetchInterval: 3000,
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
  const createVariants = useMutation({
    mutationFn: () =>
      api.createVariants(
        id,
        agents,
      ),
    onSuccess: () => {
      setCompareOpen(false)
      qc.invalidateQueries({ queryKey: ['variants', id] })
    },
  })

  useEffect(() => {
    setEvents([])
    // A long run replays thousands of events; render them in batches.
    const all: RunEvent[] = []
    let timer: number | undefined
    const flush = () => {
      timer = undefined
      setEvents([...all])
    }
    const es = new EventSource(`/api/v1/runs/${id}/events?after=0`)
    es.onmessage = (e) => {
      try {
        const ev = JSON.parse(e.data) as RunEvent
        // A reconnect starts over from the first event.
        if (all.length > 0 && ev.seq <= all[all.length - 1].seq) return
        all.push(ev)
        timer ??= window.setTimeout(flush, 100)
      } catch {
        /* ignore malformed frames */
      }
    }
    es.addEventListener('end', () => es.close())
    return () => {
      es.close()
      window.clearTimeout(timer)
    }
  }, [id])

  const automationName = useAutomationName(run ? [run] : [])
  const automation = run && automationName(run)
  const { data: machines } = useQuery({ queryKey: ['machines'], queryFn: () => api.machines() })
  const machineName = (mid: string) => machines?.items.find((m) => m.id === mid)?.name ?? refId(mid, 10)
  const result = useMemo(() => runResult(events), [events])
  const terminal = run ? ['succeeded', 'failed', 'cancelled'].includes(run.status) : false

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
        </div>
        <div className="flex shrink-0 gap-2">
          <Dialog open={compareOpen} onOpenChange={setCompareOpen}>
            <DialogTrigger asChild>
              <Button variant="ghost" size="sm">
                <GitCompare className="h-3.5 w-3.5" /> {t('runs.compareAgents')}
              </Button>
            </DialogTrigger>
            <DialogContent title={t('runs.variantsTitle')} description={t('runs.variantsHint')}>
              <form
                className="flex flex-col gap-3"
                onSubmit={(e) => {
                  e.preventDefault()
                  createVariants.mutate()
                }}
              >
                <div className="text-sm text-muted">
                  {t('common.agent')}
                  <AgentChecklist
                    ids={['claude', 'codex', ...(agentsData?.items ?? []).map((a) => a.id)]}
                    value={agents}
                    onChange={setAgents}
                  />
                </div>
                {createVariants.error && (
                  <p className="text-sm text-err">{String(createVariants.error.message)}</p>
                )}
                <div className="flex justify-end gap-2">
                  <Button type="button" variant="ghost" onClick={() => setCompareOpen(false)}>
                    {t('common.cancel')}
                  </Button>
                  <Button type="submit" variant="primary" disabled={agents.length === 0 || createVariants.isPending}>
                    {t('runs.startVariants')}
                  </Button>
                </div>
              </form>
            </DialogContent>
          </Dialog>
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
          </p>
          <Button size="sm" onClick={() => retry.mutate()} disabled={retry.isPending}>
            {t('runs.retryNow')}
          </Button>
        </div>
      )}

      <div className="mt-5 grid grid-cols-[minmax(0,1fr)_280px] gap-5">
        <div className="min-w-0 space-y-4">
          {terminal && result && (
            <section className="rounded-lg border border-line bg-panel/40 p-3">
              <h2 className="mb-1 text-sm font-medium text-fg">{t('runs.result')}</h2>
              <Markdown>{result}</Markdown>
              <div className="mt-1 flex justify-end">
                <button
                  type="button"
                  className="text-muted hover:text-fg"
                  title={t('common.copy')}
                  onClick={() => {
                    void navigator.clipboard.writeText(result)
                    setCopied(true)
                    window.setTimeout(() => setCopied(false), 1200)
                  }}
                >
                  {copied ? <Check className="h-3.5 w-3.5 text-ok" /> : <Copy className="h-3.5 w-3.5" />}
                </button>
              </div>
            </section>
          )}
          <section className="overflow-hidden rounded-lg border border-line">
            <header className="flex items-center justify-between border-b border-line bg-panel/60 px-3 py-2">
              <span className="text-sm font-medium text-fg">{t('runs.timeline')}</span>
              <span className="text-xs text-muted">{t('runs.timelineOrder')}</span>
            </header>
            <RunTimeline events={events} live={!terminal} machineName={machineName} />
          </section>
        </div>

        <aside className="space-y-4">
          <div className="rounded-lg border border-line bg-panel/40 p-3">
            <h2 className="text-xs font-medium uppercase tracking-wider text-muted">
              {t('runs.metaRun')}
            </h2>
            <dl className="mt-2 space-y-2 text-sm">
              <Meta label={t('common.status')} value={run ? statusLabel(t, run.status) : '—'} />
              <Meta label={t('common.agent')} value={run?.agentId ? <AgentName id={run.agentId} /> : '—'} />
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
              <Meta
                label={t(run?.work.type === 'pull_request' ? 'runs.prNumber' : run?.work.type === 'issue' ? 'runs.issueNumber' : 'meta.id')}
                value={run?.work.id ?? '—'}
                mono
              />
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

          {run?.errorCode && (
            <div className="rounded-lg border border-err/30 bg-err/10 p-3">
              <h2 className="text-xs font-medium uppercase tracking-wider text-err">
                {t('common.error')}
              </h2>
              <p className="mt-1 font-mono text-sm text-err">{run.errorCode}</p>
              {run.errorMessage && <p className="mt-1 text-xs text-err/80">{run.errorMessage}</p>}
            </div>
          )}

          <div className="rounded-lg border border-line bg-panel/40 p-3">
            <h2 className="text-xs font-medium uppercase tracking-wider text-muted">
              {t('runs.variants')}
            </h2>
            {run?.variantOf && (
              <Link
                to={`/runs/${run.variantOf}`}
                className="mt-1 block text-xs text-accent2 hover:underline"
              >
                {t('runs.originRun')}
              </Link>
            )}
            <div className="mt-2 space-y-1">
              {(variants?.items ?? [])
                .filter((v) => v.id !== run?.id)
                .map((v) => (
                  <Link
                    key={v.id}
                    to={`/runs/${v.id}`}
                    className="flex items-center justify-between gap-2 rounded px-1 py-0.5 text-sm hover:bg-panel2"
                  >
                    <span className="flex min-w-0 items-center gap-1.5 text-fg/90">
                      <AgentRuntimeIcon id={v.agentId} />
                      <span className="truncate">{agentName(v.variantLabel || v.agentId)}</span>
                    </span>
                    <StatusBadge status={v.status} />
                  </Link>
                ))}
              {(!variants || variants.items.length <= 1) && (
                <p className="text-sm text-muted">{t('runs.noVariants')}</p>
              )}
            </div>
          </div>
        </aside>
      </div>
    </div>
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
