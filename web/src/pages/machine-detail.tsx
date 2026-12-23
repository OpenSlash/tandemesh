import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertCircle,
  AlertTriangle,
  ArrowLeft,
  CheckCircle2,
  Clock3,
  Cpu,
  Monitor,
  RefreshCw,
  Server,
  Terminal,
} from 'lucide-react'
import { api, waitForMachineJob, type MachineJob, type RuntimeInfo, type RuntimeStatus } from '../lib/api'
import { useI18n, formatDateTime } from '../lib/i18n'
import { cn } from '../lib/utils'
import { AgentIcon } from '../components/agent-icon'
import { TerminalPanel } from '../components/terminal-panel'
import { useWorkspace } from '../lib/workspace'

export default function MachineDetailPage() {
  const { t } = useI18n()
  const { id = '' } = useParams()
  const { data: machine, isLoading } = useQuery({
    queryKey: ['machine', id],
    queryFn: () => api.machine(id),
    enabled: !!id,
    refetchInterval: 10000,
  })
  const { data: catalogData } = useQuery({ queryKey: ['runtimes'], queryFn: api.runtimes })
  const catalog = catalogData?.items ?? []
  const detected = machine?.runtimes ?? {}
  const details = machine?.runtimeDetails
  const knownIds = new Set(catalog.map((runtime) => runtime.id))
  const registryIdOf = new Map<string, string>()
  for (const runtime of catalog) {
    if (runtime.registryId) registryIdOf.set(runtime.id, runtime.registryId)
  }
  for (const status of details ?? []) {
    if (status.registryId) registryIdOf.set(status.id, status.registryId)
  }
  const extras = details
    ? details.filter((status) => !knownIds.has(status.id))
    : Object.entries(detected)
        .filter(([name]) => !knownIds.has(name))
        .map(([id, version]): RuntimeStatus => ({ id, status: 'ready', version }))
  const online =
    machine?.status === 'online' && Date.now() - new Date(machine.lastSeen).getTime() < 45000

  // Checks and installs run on the host; the plane only queues them.
  const queryClient = useQueryClient()
  const job = useMutation({
    mutationFn: async ({ start }: { key: string; start: () => Promise<MachineJob> }) => {
      const finished = await waitForMachineJob((await start()).id)
      if (finished.status === 'failed') throw new Error(t('machines.jobFailed', { error: finished.error ?? '' }))
      return finished
    },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: ['machine', id] })
      void queryClient.invalidateQueries({ queryKey: ['machines'] })
    },
  })
  const busyKey = job.isPending ? job.variables?.key : undefined
  const { workspaceId } = useWorkspace()
  const [shell, setShell] = useState(false)
  const terminalOff = (machine?.labels ?? []).includes('terminal=off')

  return (
    <div className="mx-auto max-w-[980px] px-6 py-5">
      <Link to="/machines" className="inline-flex items-center gap-1 text-sm text-muted hover:text-fg">
        <ArrowLeft className="h-3.5 w-3.5" /> {t('machines.back')}
      </Link>

      {isLoading && <p className="mt-6 text-sm text-muted">{t('common.loading')}</p>}
      {!isLoading && !machine && (
        <p className="mt-6 text-sm text-err">{t('machines.notFound')}</p>
      )}

      {machine && (
        <>
          <div className="mt-3 flex flex-wrap items-start justify-between gap-3">
            <div className="flex items-start gap-3">
              <Monitor className="mt-1 h-5 w-5 text-muted" />
              <div>
                <div className="flex items-center gap-2">
                  <h1 className="text-xl font-semibold tracking-tight">{machine.name}</h1>
                  <span
                    className={cn(
                      'rounded px-1.5 py-0.5 text-xs',
                      online ? 'bg-ok/15 text-ok' : 'bg-panel2 text-muted',
                    )}
                  >
                    {online ? t('machines.online') : t('machines.offline')}
                  </span>
                </div>
                <p className="mt-0.5 font-mono text-xs text-muted">{machine.id}</p>
              </div>
            </div>
            <div className="flex flex-wrap gap-1">
              {(machine.labels ?? []).map((label) => (
                <span key={label} className="rounded bg-panel2 px-1.5 py-0.5 font-mono text-xs text-muted">
                  {label}
                </span>
              ))}
            </div>
          </div>

          <div className="mt-4 grid gap-2 sm:grid-cols-4">
            <Metric icon={Cpu} label={t('machines.slots')} value={String(machine.concurrency)} />
            <Metric icon={Server} label={t('machines.version')} value={machine.version || '—'} />
            <Metric
              icon={Terminal}
              label={t('machines.runtimes')}
              value={String(Object.keys(detected).length)}
            />
            <Metric
              icon={Clock3}
              label={t('machines.lastSeen')}
              value={formatDateTime(machine.lastSeen)}
            />
          </div>

          {machine.metrics ? (
            <div className="mt-2 grid gap-2 sm:grid-cols-3">
              <Usage
                label={t('machines.cpu')}
                percent={machine.metrics.cpuPercent}
                value={`${machine.metrics.cpuPercent.toFixed(0)}%`}
              />
              <Usage
                label={t('machines.memory')}
                percent={
                  machine.metrics.memoryTotalBytes
                    ? (machine.metrics.memoryUsedBytes / machine.metrics.memoryTotalBytes) * 100
                    : 0
                }
                value={`${formatBytes(machine.metrics.memoryUsedBytes)} / ${formatBytes(machine.metrics.memoryTotalBytes)}`}
              />
              <Usage
                label={t('machines.disk')}
                percent={
                  machine.metrics.diskTotalBytes
                    ? (machine.metrics.diskUsedBytes / machine.metrics.diskTotalBytes) * 100
                    : 0
                }
                value={`${formatBytes(machine.metrics.diskUsedBytes)} / ${formatBytes(machine.metrics.diskTotalBytes)}`}
              />
            </div>
          ) : (
            <p className="mt-2 text-xs text-dim">{t('machines.noMetrics')}</p>
          )}

          <section className="mt-6">
            <div className="flex items-end justify-between gap-3">
              <div>
                <h2 className="text-base font-medium">{t('terminal.title')}</h2>
                <p className="mt-0.5 text-sm text-muted">
                  {terminalOff ? t('machines.terminalOff') : t('machines.terminalHint')}
                </p>
              </div>
              {!terminalOff && (
                <button
                  type="button"
                  disabled={!online && !shell}
                  title={online ? undefined : t('machines.offlineAction')}
                  onClick={() => setShell((open) => !open)}
                  className="inline-flex h-7 shrink-0 items-center gap-1.5 rounded-md border border-line2 px-2.5 text-sm text-muted hover:text-fg disabled:opacity-50"
                >
                  <Terminal className="h-3.5 w-3.5" />
                  {shell ? t('machines.hideTerminal') : t('machines.openTerminal')}
                </button>
              )}
            </div>
            {shell && !terminalOff && (
              <div className="mt-3">
                <TerminalPanel workspaceId={workspaceId || 'ws_default'} machineId={id} />
              </div>
            )}
          </section>

          <section className="mt-6">
            <div className="flex items-end justify-between gap-3">
              <div>
                <h2 className="text-base font-medium">{t('machines.runtimeMatrix')}</h2>
                <p className="mt-0.5 text-sm text-muted">{t('machines.runtimeMatrixHint')}</p>
              </div>
              <div className="flex shrink-0 items-center gap-2">
                <Link
                  to={`/machines/registry?host=${encodeURIComponent(id)}`}
                  className="text-sm text-accent2 hover:underline"
                >
                  {t('machines.browseAgents')}
                </Link>
                <button
                  type="button"
                  disabled={!online || job.isPending}
                  title={online ? undefined : t('machines.offlineAction')}
                  onClick={() => job.mutate({ key: 'check', start: () => api.checkMachineRuntimes(id) })}
                  className="inline-flex h-7 shrink-0 items-center gap-1.5 rounded-md border border-line2 px-2.5 text-sm text-muted hover:text-fg disabled:opacity-50"
                >
                  <RefreshCw className={cn('h-3.5 w-3.5', busyKey === 'check' && 'animate-spin')} />
                  {busyKey === 'check' ? t('machines.checking') : t('machines.checkNow')}
                </button>
              </div>
            </div>
            {job.error && <p className="mt-2 text-sm text-err">{job.error.message}</p>}
            <div className="mt-3 overflow-hidden rounded-lg border border-line">
              {catalog
                .map((runtime) => ({
                  runtime,
                  status:
                    details?.find((item) => item.id === runtime.id) ??
                    (detected[runtime.id]
                      ? ({ id: runtime.id, status: 'ready', version: detected[runtime.id] } as RuntimeStatus)
                      : ({ id: runtime.id, status: 'missing' } as RuntimeStatus)),
                }))
                // What this host has, or nearly has, comes before the rest of the catalog.
                .sort((a, b) => statusRank[a.status.status] - statusRank[b.status.status])
                .map(({ runtime, status }) => (
                  <RuntimeRow key={runtime.id} runtime={runtime} status={status} machineId={id} />
                ))}
            </div>
          </section>

          {extras.length > 0 && (
            <section className="mt-5">
              <h2 className="text-base font-medium">{t('machines.detectedExtras')}</h2>
              <p className="mt-0.5 text-sm text-muted">{t('machines.detectedExtrasHint')}</p>
              <div className="mt-2 flex flex-wrap gap-1.5">
                {extras.map((status) => (
                  <span
                    key={status.id}
                    title={status.launcher}
                    className={cn(
                      'inline-flex items-center gap-1.5 rounded px-2 py-1 font-mono text-xs',
                      status.status === 'ready' ? 'bg-panel2 text-muted' : 'bg-warn/10 text-warn',
                    )}
                  >
                    <AgentIcon registryId={status.registryId} name={status.id} className="h-3 w-3" />
                    {status.id} <span className="text-fg/60">{status.version}</span>
                    {status.source && status.source !== 'path' && (
                      <span className="ml-1 text-dim">· {sourceLabel(t, status.source)}</span>
                    )}
                  </span>
                ))}
              </div>
            </section>
          )}

          <section className="mt-5">
            <h2 className="text-base font-medium">{t('machines.configuredAgents')}</h2>
            <p className="mt-0.5 text-sm text-muted">{t('machines.configuredAgentsHint')}</p>
            <div className="mt-2 flex flex-wrap gap-1.5">
              {machine.agents.map((agent) => (
                <span
                  key={agent}
                  className="inline-flex items-center gap-1.5 rounded bg-accent/10 px-2 py-1 text-xs text-accent2"
                >
                  <AgentIcon registryId={registryIdOf.get(agent)} name={agent} className="h-3 w-3" />
                  {agent}
                </span>
              ))}
              {machine.agents.length === 0 && (
                <span className="text-xs text-dim">{t('common.none')}</span>
              )}
            </div>
          </section>

          <p className="mt-6 text-xs text-dim">{t('machines.detectionNote')}</p>
        </>
      )}
    </div>
  )
}

function sourceLabel(t: (key: string) => string, source: NonNullable<RuntimeStatus['source']>) {
  switch (source) {
    case 'registry':
      return t('machines.sourceRegistry')
    case 'custom':
      return t('machines.sourceCustom')
    case 'flag':
      return t('machines.sourceFlag')
    default:
      return ''
  }
}

const statusRank: Record<RuntimeStatus['status'], number> = {
  ready: 0,
  broken: 1,
  'adapter-missing': 2,
  unsupported: 3,
  missing: 4,
}

function RuntimeRow({ runtime, status, machineId }: { runtime: RuntimeInfo; status: RuntimeStatus; machineId: string }) {
  const { t } = useI18n()
  // Installing happens in one place: the agent list, preset to this host.
  const installLink = (
    <Link
      to={`/machines/registry?host=${encodeURIComponent(machineId)}&q=${encodeURIComponent(runtime.id)}`}
      className="text-xs text-accent2 hover:underline"
    >
      {t('machines.goInstall')}
    </Link>
  )

  return (
    <div className="flex flex-wrap items-center gap-2 border-b border-line/60 px-3 py-2.5 last:border-0">
      <AgentIcon registryId={status.registryId ?? runtime.registryId} name={runtime.name} className="h-3.5 w-3.5 text-fg/80" />
      <span className="text-base font-medium">{runtime.name}</span>
      <span className="font-mono text-xs text-muted">{runtime.id}</span>
      {runtime.acp && <span className="rounded bg-accent/10 px-1 py-0.5 text-xs text-accent2">ACP</span>}
      <span className="ml-auto flex items-center gap-1.5 text-xs">
        {status.status === 'ready' && (
          <>
            {status.signedIn === false ? (
              <>
                <AlertTriangle className="h-3.5 w-3.5 text-warn" />
                <span className="text-warn" title={t('machines.signedOutHint')}>{t('machines.signedOut')}</span>
              </>
            ) : (
              <>
                <CheckCircle2 className="h-3.5 w-3.5 text-ok" />
                <span className="text-ok">{t('machines.statusReady')}</span>
              </>
            )}
            {status.source && status.source !== 'path' && (
              <span className="rounded bg-panel2 px-1 text-muted">{sourceLabel(t, status.source)}</span>
            )}
            {status.loadSession !== undefined && (
              <span
                className={`rounded px-1 ${status.loadSession ? 'bg-ok/10 text-ok' : 'bg-panel2 text-muted'}`}
                title={t(status.loadSession ? 'machines.resumesHint' : 'machines.noResumeHint')}
              >
                {t(status.loadSession ? 'machines.resumes' : 'machines.noResume')}
              </span>
            )}
            <span className="max-w-[180px] truncate font-mono text-muted" title={status.launcher ?? status.version}>
              {status.version}
            </span>
          </>
        )}
        {status.status === 'adapter-missing' && (
          <>
            <AlertTriangle className="h-3.5 w-3.5 text-warn" />
            <span className="text-warn">{t('machines.statusAdapterMissing')}</span>
          </>
        )}
        {status.status === 'broken' && (
          <>
            <AlertTriangle className="h-3.5 w-3.5 text-err" />
            <span className="text-err">{t('machines.statusBroken')}</span>
          </>
        )}
        {status.status === 'unsupported' && (
          <>
            <AlertCircle className="h-3.5 w-3.5 text-dim" />
            <span className="text-muted">{t('machines.statusUnsupported')}</span>
          </>
        )}
        {status.status === 'missing' && (
          <>
            <AlertCircle className="h-3.5 w-3.5 text-dim" />
            <span className="text-muted">{t('machines.statusMissing')}</span>
          </>
        )}
      </span>
      {status.status === 'adapter-missing' && (
        <div className="flex w-full flex-wrap items-center gap-2 pl-5">
          <span className="text-xs text-muted">
            {t('machines.adapterMissingHint', { launcher: status.launcher ?? '' })}
          </span>
          {installLink}
        </div>
      )}
      {status.status === 'broken' && (
        <div className="flex w-full flex-wrap items-center gap-2 pl-5">
          <span className="break-all font-mono text-xs text-err/90">{status.error}</span>
          {installLink}
        </div>
      )}
      {status.status === 'missing' && <div className="w-full pl-5">{installLink}</div>}
    </div>
  )
}

function Metric({
  icon: Icon,
  label,
  value,
}: {
  icon: typeof Cpu
  label: string
  value: string
}) {
  return (
    <div className="rounded-lg border border-line bg-panel/40 p-3">
      <div className="flex items-center gap-1.5 text-xs uppercase tracking-wider text-dim">
        <Icon className="h-3 w-3" />
        {label}
      </div>
      <p className="mt-1 truncate text-sm text-fg" title={value}>
        {value}
      </p>
    </div>
  )
}
function Usage({ label, percent, value }: { label: string; percent: number; value: string }) {
  const bounded = Math.max(0, Math.min(100, percent))
  return (
    <div className="rounded-lg border border-line bg-panel/40 p-3">
      <div className="flex items-center justify-between text-xs uppercase tracking-wider text-dim">
        <span>{label}</span>
        <span className="text-muted">{bounded.toFixed(0)}%</span>
      </div>
      <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-panel2">
        <div
          className={cn(
            'h-full rounded-full',
            bounded >= 90 ? 'bg-err' : bounded >= 70 ? 'bg-warn' : 'bg-ok',
          )}
          style={{ width: `${bounded}%` }}
        />
      </div>
      <p className="mt-1 truncate font-mono text-xs text-muted" title={value}>
        {value}
      </p>
    </div>
  )
}

function formatBytes(value: number): string {
  if (!value) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let size = value
  let unit = 0
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024
    unit++
  }
  return `${size.toFixed(size >= 10 || unit === 0 ? 0 : 1)} ${units[unit]}`
}