import { useI18n } from '../lib/i18n'
import { useState } from 'react'
import { Navigate, useNavigate, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowUpRight, Plus, TerminalSquare, Zap } from 'lucide-react'
import { api, type Run } from '../lib/api'
import { runTitle, useAutomationName } from '../lib/run'
import { useWorkspace } from '../lib/workspace'
import { age, refId } from '../lib/utils'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { Dialog, DialogContent, DialogTrigger } from '../components/ui/dialog'
import { Badge } from '../components/ui/badge'
import { Segmented } from '../components/ui/segmented'
import { Table, TableBody, TableCell, TableFrame, TableHead, TableHeader, TableRow } from '../components/ui/table'
import { RetryChip, StatusBadge } from '../components/status'
import { usePagedList } from '../lib/use-paged'
import { RunTabs } from '../components/page-tabs'
import { AgentName, AgentSelect } from '../components/agent-name'
import { SourceName, sourceOf } from '../components/source'

const FILTERS: { key: string; labelKey: string }[] = [
  { key: '', labelKey: 'common.all' },
  { key: 'queued', labelKey: 'status.queued' },
  { key: 'running', labelKey: 'status.running' },
  { key: 'succeeded', labelKey: 'status.succeeded' },
  { key: 'failed', labelKey: 'status.failed' },
]

export default function RunsPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const { scope, workspaceId } = useWorkspace()
  const [searchParams, setSearchParams] = useSearchParams()
  const filter = searchParams.get('filter') ?? ''
  const setFilter = (key: string) =>
    setSearchParams((prev) => {
      const next = new URLSearchParams(prev)
      if (key) next.set('filter', key)
      else next.delete('filter')
      return next
    })

  const { items: runs, isLoading, error, hasMore, loadingMore, loadMore } = usePagedList(
    ['runs', 'paged', filter, scope],
    (cursor) => api.runs(scope, filter || undefined, cursor),
    { refetchInterval: 2000 },
  )

  const [open, setOpen] = useState(false)
  const [repo, setRepo] = useState('acme/api')
  const [prompt, setPrompt] = useState('')
  const [agent, setAgent] = useState('claude')

  const create = useMutation({
    mutationFn: () => api.createRun({ repo, prompt, agentId: agent, workspaceId }),
    onSuccess: (run) => {
      setOpen(false)
      setPrompt('')
      qc.invalidateQueries({ queryKey: ['runs'] })
      navigate(`/runs/${run.id}`)
    },
  })

  const { data: agentsData } = useQuery({
    queryKey: ['agents', workspaceId],
    queryFn: () => api.agents(workspaceId),
  })
  const { data: machinesData } = useQuery({ queryKey: ['machines'], queryFn: () => api.machines() })
  const automationName = useAutomationName(runs)
  const machineNames = new Map((machinesData?.items ?? []).map((m) => [m.id, m.name]))

  // Notifications sent before Needs you had its own page link here.
  if (filter === 'attention') return <Navigate to="/needs-you" replace />

  return (
    <div className="px-6 py-5">
      <RunTabs />
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">{t('page.runs')}</h1>
          <p className="mt-0.5 text-sm text-muted">{t('runs.subtitle')}</p>
        </div>
        <Dialog open={open} onOpenChange={setOpen}>
          <DialogTrigger asChild>
            <Button variant="primary">
              <Plus className="h-3.5 w-3.5" /> {t('runs.newRun')}
            </Button>
          </DialogTrigger>
          <DialogContent title={t('runs.newRun')} description={t('runs.newRunHint')}>
            <form
              className="flex flex-col gap-3"
              onSubmit={(e) => {
                e.preventDefault()
                create.mutate()
              }}
            >
              <label className="text-sm text-muted">
                {t('common.repository')}
                <Input className="mt-1" value={repo} onChange={(e) => setRepo(e.target.value)} />
              </label>
              <label className="text-sm text-muted">
                {t('common.agent')}
                <AgentSelect className="mt-1" ids={['claude', ...(agentsData?.items ?? []).map((a) => a.id)]} value={agent} onChange={setAgent} />
              </label>
              <label className="text-sm text-muted">
                {t('runs.taskLabel')}
                <Input
                  className="mt-1"
                  value={prompt}
                  onChange={(e) => setPrompt(e.target.value)}
                  placeholder={t('runs.taskPlaceholder')}
                />
              </label>
              {create.error && (
                <p className="text-sm text-err">{String(create.error.message)}</p>
              )}
              <div className="mt-1 flex justify-end gap-2">
                <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
                  {t('common.cancel')}
                </Button>
                <Button type="submit" variant="primary" disabled={!prompt || create.isPending}>
                  {create.isPending ? t('runs.starting') : t('runs.startRun')}
                </Button>
              </div>
            </form>
          </DialogContent>
        </Dialog>
      </div>

      <div className="mt-4 flex items-center gap-1 border-b border-line pb-2">
        <Segmented value={filter} onChange={setFilter} options={FILTERS.map((f) => ({ value: f.key, label: t(f.labelKey) }))} />
        <span className="ml-auto text-sm text-muted">{t('runs.count', { count: hasMore ? `${runs.length}+` : runs.length })}</span>
      </div>

      {error && <p className="mt-4 text-sm text-err">{String(error.message)}</p>}
      {isLoading && <p className="mt-6 text-sm text-muted">{t('common.loading')}</p>}

      <TableFrame className="mt-2">
        <Table className="min-w-[760px]">
          <TableHeader>
            <TableRow>
              <TableHead className="w-[110px]">{t('common.status')}</TableHead>
              <TableHead>{t('common.source')}</TableHead>
              <TableHead className="w-[150px]">{t('runs.colRepo')}</TableHead>
              <TableHead className="w-[170px]">{t('common.agent')}</TableHead>
              <TableHead className="w-[120px]">{t('runs.colMachine')}</TableHead>
              <TableHead className="w-[70px] text-right">{t('runs.colAge')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {runs.map((run) => (
              <Row
                key={run.id}
                run={run}
                automation={automationName(run)}
                machineName={run.machineId ? machineNames.get(run.machineId) : undefined}
                onOpen={() => navigate(`/runs/${run.id}`)}
              />
            ))}
          </TableBody>
        </Table>
        {!isLoading && runs.length === 0 && (
          <div className="flex flex-col items-center justify-center gap-2 py-16 text-muted">
            <TerminalSquare className="h-6 w-6 opacity-40" />
            <p className="text-base">{t('runs.empty')}</p>
            <p className="text-xs">{t('runs.emptyHint')}</p>
          </div>
        )}
      </TableFrame>
      {hasMore && (
        <div className="mt-3 flex justify-center">
          <Button size="sm" onClick={loadMore} disabled={loadingMore}>
            {loadingMore ? t('common.loading') : t('common.loadMore')}
          </Button>
        </div>
      )}
    </div>
  )
}

function Row({
  run,
  automation,
  machineName,
  onOpen,
}: {
  run: Run
  automation?: string
  machineName?: string
  onOpen: () => void
}) {
  const { t } = useI18n()
  const title = runTitle(run)
  return (
    <TableRow
      onClick={onOpen}
      className="cursor-pointer transition-colors"
    >
      <TableCell>
        <StatusBadge status={run.status} />
        <RetryChip run={run} className="ml-1.5" />
        {run.attention && (
          <Badge variant="warn" className="ml-1.5">{t(`attention.${run.attention.reason}`)}</Badge>
        )}
      </TableCell>
      <TableCell>
        <div className="flex min-w-0 items-center gap-2" title={`${run.work.provider}:${run.work.id}`}>
          <Badge><SourceName source={sourceOf(run.work)} /></Badge>
          {run.work.url ? (
            <a
              href={run.work.url}
              target="_blank"
              rel="noreferrer"
              onClick={(e) => e.stopPropagation()}
              className="inline-flex min-w-0 items-center gap-1 text-fg/90 hover:text-accent2"
            >
              <span className="truncate">{title}</span>
              <ArrowUpRight className="h-3 w-3 shrink-0 opacity-50" />
            </a>
          ) : (
            <span className="truncate text-fg/90">{title}</span>
          )}
        </div>
        {automation && (
          <p className="mt-0.5 flex items-center gap-1 text-xs text-muted" title={automation}>
            <Zap aria-hidden className="h-3 w-3 shrink-0" />
            <span className="truncate">{automation}</span>
          </p>
        )}
      </TableCell>
      <TableCell className="truncate text-muted" title={run.repo}>
        {run.repo ? shortRepo(run.repo) : '—'}
      </TableCell>
      <TableCell className="truncate text-muted" title={run.agentId}>
        {run.agentId ? <AgentName id={run.agentId} /> : '—'}
      </TableCell>
      <TableCell className="truncate text-muted" title={run.machineId}>
        {machineName || (run.machineId ? refId(run.machineId, 8) : '—')}
      </TableCell>
      <TableCell className="text-right text-sm text-muted">{age(run.createdAt)}</TableCell>
    </TableRow>
  )
}

// shortRepo keeps the last folder of a local path; "owner/name" stays as is.
function shortRepo(repo: string) {
  if (!repo.startsWith('/') && !/^[A-Za-z]:\\/.test(repo)) return repo
  return repo.split(/[\\/]/).filter(Boolean).pop() || repo
}
