import { useI18n } from '../lib/i18n'
import { useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowUpRight, Plus, TerminalSquare } from 'lucide-react'
import { api, type Run } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { age, cn, refId } from '../lib/utils'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { Dialog, DialogContent, DialogTrigger } from '../components/ui/dialog'
import { StatusBadge } from '../components/status'
import { usePagedList } from '../lib/use-paged'
import { NeedsYouList } from '../components/needs-you-list'
import { useAgentName } from '../lib/agent-label'
import { Select } from '../components/ui/select'

const FILTERS: { key: string; labelKey: string }[] = [
  { key: '', labelKey: 'common.all' },
  { key: 'queued', labelKey: 'status.queued' },
  { key: 'running', labelKey: 'status.running' },
  { key: 'succeeded', labelKey: 'status.succeeded' },
  { key: 'failed', labelKey: 'status.failed' },
  { key: 'attention', labelKey: 'nav.needsYou' },
]

export default function RunsPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const { workspaceId } = useWorkspace()
  // The filter lives in the URL so the rail's "Needs you" link can open it.
  const [searchParams, setSearchParams] = useSearchParams()
  const filter = searchParams.get('filter') ?? ''
  const setFilter = (key: string) =>
    setSearchParams((prev) => {
      const next = new URLSearchParams(prev)
      if (key) next.set('filter', key)
      else next.delete('filter')
      return next
    })
  const scope = searchParams.get('scope') === 'all' ? 'all' : workspaceId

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
  const agentName = useAgentName()
  const machineNames = new Map((machinesData?.items ?? []).map((m) => [m.id, m.name]))

  return (
    <div className="px-6 py-5">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-[18px] font-semibold tracking-tight">{t('page.runs')}</h1>
          <p className="mt-0.5 text-[12px] text-muted">{t('runs.subtitle')}</p>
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
              <label className="text-[12px] text-muted">
                {t('common.repository')}
                <Input className="mt-1" value={repo} onChange={(e) => setRepo(e.target.value)} />
              </label>
              <label className="text-[12px] text-muted">
                {t('common.agent')}
                <Select className="mt-1" value={agent} onChange={setAgent}>
                  <option value="claude">claude</option>
                  {(agentsData?.items ?? []).map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name}
                    </option>
                  ))}
                </Select>
              </label>
              <label className="text-[12px] text-muted">
                {t('runs.taskLabel')}
                <Input
                  className="mt-1"
                  value={prompt}
                  onChange={(e) => setPrompt(e.target.value)}
                  placeholder={t('runs.taskPlaceholder')}
                />
              </label>
              {create.error && (
                <p className="text-[12px] text-err">{String(create.error.message)}</p>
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
        {FILTERS.map((f) => (
          <button
            key={f.key}
            onClick={() => setFilter(f.key)}
            className={cn(
              'rounded-md px-2.5 py-1 text-[12px] transition-colors',
              filter === f.key ? 'bg-panel2 text-fg' : 'text-muted hover:text-fg',
            )}
          >
            {t(f.labelKey)}
          </button>
        ))}
        {filter !== 'attention' && <span className="ml-auto text-[12px] text-muted">{t('runs.count', { count: hasMore ? `${runs.length}+` : runs.length })}</span>}
      </div>

      {filter === 'attention' ? (
        <NeedsYouList />
      ) : (
      <>
      {error && <p className="mt-4 text-[12px] text-err">{String(error.message)}</p>}
      {isLoading && <p className="mt-6 text-[12px] text-muted">{t('common.loading')}</p>}

      <div className="mt-2 overflow-hidden rounded-lg border border-line">
        <table className="w-full table-fixed border-collapse text-left">
          <thead>
            <tr className="bg-panel/80 text-[11px] uppercase tracking-wider text-muted/80">
              <th className="w-[110px] px-3 py-2 font-medium">{t('common.status')}</th>
              <th className="w-[120px] px-3 py-2 font-medium">{t('runs.colRun')}</th>
              <th className="px-3 py-2 font-medium">{t('common.source')}</th>
              <th className="w-[150px] px-3 py-2 font-medium">{t('runs.colRepo')}</th>
              <th className="w-[110px] px-3 py-2 font-medium">{t('common.agent')}</th>
              <th className="w-[120px] px-3 py-2 font-medium">{t('runs.colMachine')}</th>
              <th className="w-[70px] px-3 py-2 text-right font-medium">{t('runs.colAge')}</th>
            </tr>
          </thead>
          <tbody>
            {runs.map((run) => (
              <Row
                key={run.id}
                run={run}
                agentName={agentName(run.agentId)}
                machineName={run.machineId ? machineNames.get(run.machineId) : undefined}
                onOpen={() => navigate(`/runs/${run.id}`)}
              />
            ))}
          </tbody>
        </table>
        {!isLoading && runs.length === 0 && (
          <div className="flex flex-col items-center justify-center gap-2 py-16 text-muted">
            <TerminalSquare className="h-6 w-6 opacity-40" />
            <p className="text-[13px]">{filter === 'attention' ? t('runs.nothingNeedsYou') : t('runs.empty')}</p>
            {filter !== 'attention' && <p className="text-[11px]">{t('runs.emptyHint')}</p>}
          </div>
        )}
      </div>
      {hasMore && (
        <div className="mt-3 flex justify-center">
          <Button size="sm" onClick={loadMore} disabled={loadingMore}>
            {loadingMore ? t('common.loading') : t('common.loadMore')}
          </Button>
        </div>
      )}
      </>
      )}
    </div>
  )
}

// runTitle names what a run worked on: the chat message for a session turn,
// whose snapshot only repeats the session, else the work item's title.
function runTitle(run: Run) {
  const prompt = run.prompt?.trim().split('\n')[0]
  const title = run.snapshot?.title?.trim()
  return (run.role === 'chat' ? prompt || title : title || prompt) || run.work.id
}

function Row({
  run,
  agentName,
  machineName,
  onOpen,
}: {
  run: Run
  agentName: string
  machineName?: string
  onOpen: () => void
}) {
  const { t } = useI18n()
  const session = run.work.type === 'session'
  const origin = session ? t('runs.fromSession') : run.work.provider
  const title = runTitle(run)
  return (
    <tr
      onClick={onOpen}
      className="cursor-pointer border-t border-line text-[12.5px] transition-colors hover:bg-panel2/50"
    >
      <td className="px-3 py-2">
        <StatusBadge status={run.status} />
        {run.attention && (
          <span className="ml-1.5 rounded bg-warn/15 px-1 text-[10px] text-warn">{t(`attention.${run.attention.reason}`)}</span>
        )}
      </td>
      <td className="px-3 py-2 font-mono text-[11.5px] text-muted">{refId(run.id)}</td>
      <td className="px-3 py-2">
        <div className="flex min-w-0 items-center gap-2" title={`${run.work.provider}:${run.work.id}`}>
          <span className="shrink-0 rounded bg-panel2 px-1.5 py-0.5 text-[10.5px] text-muted">{origin}</span>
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
      </td>
      <td className="truncate px-3 py-2 text-muted" title={run.repo}>
        {run.repo ? shortRepo(run.repo) : '—'}
      </td>
      <td className="truncate px-3 py-2 text-muted" title={run.agentId}>
        {agentName || '—'}
      </td>
      <td className="truncate px-3 py-2 text-muted" title={run.machineId}>
        {machineName || (run.machineId ? refId(run.machineId, 8) : '—')}
      </td>
      <td className="px-3 py-2 text-right text-[11.5px] text-muted">{age(run.createdAt)}</td>
    </tr>
  )
}

// shortRepo keeps the last folder of a local path; "owner/name" stays as is.
function shortRepo(repo: string) {
  if (!repo.startsWith('/') && !/^[A-Za-z]:\\/.test(repo)) return repo
  return repo.split(/[\\/]/).filter(Boolean).pop() || repo
}
