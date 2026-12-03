import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Monitor, Cpu, Terminal, Power, PauseCircle, ArrowUpCircle } from 'lucide-react'
import { api, waitForMachineJob, type Machine } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Button } from '../components/ui/button'
import { ConnectMachineDialog, machineOS } from '../components/connect-machine-dialog'
import { MachinesTabs } from '../components/machines-tabs'
import { AgentIcon } from '../components/agent-icon'

export default function MachinesPage() {
  const { t } = useI18n()
  const { data, isLoading } = useQuery({
    queryKey: ['machines'],
    queryFn: api.machines,
    refetchInterval: 10000,
  })
  const machines = data?.items ?? []
  const { data: catalogData } = useQuery({ queryKey: ['runtimes'], queryFn: api.runtimes })
  const registryIdOf = new Map((catalogData?.items ?? []).map((runtime) => [runtime.id, runtime.registryId]))
  const { data: info } = useQuery({ queryKey: ['system-info'], queryFn: api.systemInfo })
  const now = Date.now()

  return (
    <div className="mx-auto max-w-[1100px] px-6 py-5">
      <MachinesTabs />
      <div className="flex items-start justify-between gap-3">
        <div>
          <h1 className="text-[18px] font-semibold tracking-tight">{t('page.machines')}</h1>
          <p className="mt-0.5 text-[12px] text-muted">{t('machines.subtitle')}</p>
        </div>
        <ConnectMachineDialog />
      </div>

      {isLoading && <p className="mt-4 text-[12px] text-muted">{t('common.loading')}</p>}

      <div className="mt-4 space-y-3">
        {machines.map((machine) => {
          const online = machine.status === 'online' && now - new Date(machine.lastSeen).getTime() < 45000
          const runtimes = Object.entries(machine.runtimes ?? {})
          // Installed CLIs that cannot run yet stay visible, so they do not
          // look undetected.
          const needsAdapter = (machine.runtimeDetails ?? []).filter((item) => item.status === 'adapter-missing' || item.status === 'broken')
          return (
            <div key={machine.id} className="rounded-lg border border-line bg-panel/40 p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="flex items-start gap-3">
                  <Monitor className="mt-0.5 h-4 w-4 text-muted" />
                  <div>
                    <div className="flex items-center gap-2">
                      <Link to={`/machines/${machine.id}`} className="text-[13px] font-medium hover:text-accent2">
                        {machine.name}
                      </Link>
                      <span
                        className={cn(
                          'rounded px-1.5 py-0.5 text-[10px]',
                          online ? 'bg-ok/15 text-ok' : 'bg-panel2 text-muted',
                        )}
                      >
                        {online ? t('machines.online') : t('machines.offline')}
                      </span>
                    </div>
                    <p className="mt-0.5 font-mono text-[10.5px] text-muted">
                      {machine.id}
                      {machine.version && <span className="ml-2">agentd {machine.version}</span>}
                    </p>
                    {info?.version && machine.version && machine.version !== info.version && (
                      <div className="mt-1 flex items-center gap-2 text-[11px] text-warn">
                        <span>{t('machines.versionMismatch', { agentd: machine.version, plane: info.version })}</span>
                        <AgentdUpgrade machine={machine} online={online} release={info.agentdInstaller?.version} />
                      </div>
                    )}
                    <div className="mt-1 flex flex-wrap gap-1">
                      {(machine.labels ?? []).map((label) => (
                        <span key={label} className="rounded bg-panel2 px-1.5 py-0.5 font-mono text-[10px] text-muted">{label}</span>
                      ))}
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-3 text-[11px] text-muted">
                  <span>{t('machines.slots')}: {machine.concurrency}</span>
                  <span>{new Date(machine.lastSeen).toLocaleString()}</span>
                  <MachineStatusControl machine={machine} />
                </div>
              </div>

              <div className="mt-3 grid gap-3 sm:grid-cols-2">
                <div>
                  <div className="flex items-center gap-1.5 text-[10.5px] uppercase tracking-wider text-muted/70">
                    <Terminal className="h-3 w-3" />
                    {t('machines.runtimes')}
                  </div>
                  <div className="mt-1 flex flex-wrap gap-1">
                    {runtimes.map(([name, version]) => (
                      <span
                        key={name}
                        className="inline-flex items-center gap-1 rounded bg-panel2 px-1.5 py-0.5 font-mono text-[10.5px] text-fg/80"
                        title={version}
                      >
                        <AgentIcon registryId={registryIdOf.get(name) ?? (machine.runtimeDetails ?? []).find((d) => d.id === name)?.registryId} name={name} className="h-3 w-3" />
                        {name} <span className="text-muted">{version.slice(0, 18)}</span>
                      </span>
                    ))}
                    {needsAdapter.map((item) => (
                      <Link
                        key={item.id}
                        to={`/machines/${machine.id}`}
                        className="inline-flex items-center gap-1 rounded bg-warn/10 px-1.5 py-0.5 font-mono text-[10.5px] text-warn hover:underline"
                        title={item.status === 'broken' ? item.error : t('machines.adapterMissingHint', { launcher: item.launcher ?? '' })}
                      >
                        <AgentIcon registryId={registryIdOf.get(item.id)} name={item.id} className="h-3 w-3" />
                        {item.id} <span className="font-sans">· {t(item.status === 'broken' ? 'machines.statusBroken' : 'machines.statusAdapterMissing')}</span>
                      </Link>
                    ))}
                    {runtimes.length === 0 && needsAdapter.length === 0 && (
                      <span className="text-[11px] text-warn">{t('machines.noRuntimes')}</span>
                    )}
                  </div>
                </div>
                <div>
                  <div className="flex items-center gap-1.5 text-[10.5px] uppercase tracking-wider text-muted/70">
                    <Cpu className="h-3 w-3" />
                    {t('machines.agents')}
                  </div>
                  <div className="mt-1 flex flex-wrap gap-1">
                    {machine.agents.map((agent) => (
                      <span
                        key={agent}
                        className="inline-flex items-center gap-1 rounded bg-accent/10 px-1.5 py-0.5 text-[10.5px] text-accent2"
                      >
                        <AgentIcon
                          registryId={registryIdOf.get(agent) ?? (machine.runtimeDetails ?? []).find((d) => d.id === agent)?.registryId}
                          name={agent}
                          className="h-3 w-3"
                        />
                        {agent}
                      </span>
                    ))}
                    {machine.agents.length === 0 && (
                      <span className="text-[11px] text-muted/70">{t('common.none')}</span>
                    )}
                  </div>
                </div>
              </div>

              {machine.metrics ? (
                <div className="mt-3 grid gap-3 border-t border-line/60 pt-3 sm:grid-cols-3">
                  <ResourceBar
                    label={t('machines.cpu')}
                    value={`${machine.metrics.cpuPercent.toFixed(0)}%`}
                    ratio={machine.metrics.cpuPercent / 100}
                  />
                  <ResourceBar
                    label={t('machines.memory')}
                    value={`${formatBytes(machine.metrics.memoryUsedBytes)} / ${formatBytes(machine.metrics.memoryTotalBytes)}`}
                    ratio={
                      machine.metrics.memoryTotalBytes
                        ? machine.metrics.memoryUsedBytes / machine.metrics.memoryTotalBytes
                        : 0
                    }
                  />
                  <ResourceBar
                    label={t('machines.disk')}
                    value={`${formatBytes(machine.metrics.diskUsedBytes)} / ${formatBytes(machine.metrics.diskTotalBytes)}`}
                    ratio={
                      machine.metrics.diskTotalBytes
                        ? machine.metrics.diskUsedBytes / machine.metrics.diskTotalBytes
                        : 0
                    }
                  />
                </div>
              ) : (
                <p className="mt-3 border-t border-line/60 pt-3 text-[10.5px] text-muted/60">
                  {t('machines.noMetrics')}
                </p>
              )}
              {!online && <TakeoverControl machine={machine} machines={machines} />}
              {!online && <DeleteMachineControl machine={machine} />}
            </div>
          )
        })}

        {!isLoading && machines.length === 0 && (
          <div className="rounded-lg border border-dashed border-line2 px-4 py-12 text-center">
            <p className="text-[12.5px] font-medium">{t('machines.empty')}</p>
            <p className="mt-1 text-[11.5px] text-muted">{t('machines.emptyHint')}</p>
            <code className="mt-3 inline-block rounded bg-panel2 px-2 py-1 font-mono text-[11px] text-muted">
              tandemesh-agentd -plane http://127.0.0.1:8080
            </code>
            <div className="mt-3 flex justify-center">
              <ConnectMachineDialog />
            </div>
          </div>
        )}
      </div>

    </div>
  )
}

function MachineStatusControl({ machine }: { machine: Machine }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const update = useMutation({
    mutationFn: (status: string) => api.setMachineStatus(machine.id, status),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['machines'] }),
  })
  if (machine.status === 'draining') {
    return (
      <Button size="sm" variant="ghost" disabled={update.isPending} onClick={() => update.mutate('online')}><Power className="h-3 w-3" /> {t('machines.resume')}</Button>
    )
  }
  if (machine.status === 'online') {
    return (
      <Button size="sm" variant="ghost" disabled={update.isPending} onClick={() => update.mutate('draining')}><PauseCircle className="h-3 w-3" /> {t('machines.drain')}</Button>
    )
  }
  return null
}

function TakeoverControl({ machine, machines }: { machine: Machine; machines: Machine[] }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [target, setTarget] = useState('')
  const takeover = useMutation({
    mutationFn: () => api.takeoverMachine(machine.id, target),
    onSuccess: () => {
      setTarget('')
      qc.invalidateQueries({ queryKey: ['machines'] })
    },
  })
  const others = machines.filter(
    (m) =>
      m.id !== machine.id &&
      m.status === 'online' &&
      Date.now() - new Date(m.lastSeen).getTime() < 45000,
  )
  if (others.length === 0) {
    return (
      <div className="mt-3 border-t border-line pt-3">
        <p className="text-[11px] text-muted">{t('machines.takeoverNoTarget')}</p>
      </div>
    )
  }
  return (
    <div className="mt-3 border-t border-line pt-3">
      <p className="text-[11px] text-muted">{t('machines.takeoverHint')}</p>
      <div className="mt-2 flex flex-wrap items-center gap-2">
        <select
          value={target}
          onChange={(e) => setTarget(e.target.value)}
          className="h-7 rounded-md border border-line2 bg-panel px-2 text-[11.5px] text-fg"
        >
          <option value="">{t('machines.takeoverTarget')}</option>
          {others.map((m) => (
            <option key={m.id} value={m.id}>
              {m.name}
            </option>
          ))}
        </select>
        <Button size="sm" variant="primary" disabled={!target || takeover.isPending} onClick={() => takeover.mutate()}>
          {t('machines.takeover')}
        </Button>
      </div>
    </div>
  )
}
// Deleting is for hosts that will not come back, such as a renamed desktop.
// The server refuses while agents or connections still point at the host.
function DeleteMachineControl({ machine }: { machine: Machine }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  // Confirmed inline: the desktop webview does not implement window.confirm.
  const [confirming, setConfirming] = useState(false)
  const remove = useMutation({
    mutationFn: () => api.deleteMachine(machine.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['machines'] }),
    onError: () => setConfirming(false),
  })
  return (
    <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-line pt-3">
      <p className="flex-1 text-[11px] text-muted">{t('machines.deleteHint')}</p>
      {confirming ? (
        <>
          <Button size="sm" variant="ghost" disabled={remove.isPending} onClick={() => setConfirming(false)}>
            {t('common.cancel')}
          </Button>
          <Button size="sm" variant="danger" disabled={remove.isPending} onClick={() => remove.mutate()}>
            {t('machines.deleteConfirm')}
          </Button>
        </>
      ) : (
        <Button size="sm" variant="danger" onClick={() => setConfirming(true)}>
          {t('machines.delete')}
        </Button>
      )}
      {remove.error && <p className="w-full text-[11px] text-err">{remove.error.message}</p>}
    </div>
  )
}

function ResourceBar({ label, value, ratio }: { label: string; value: string; ratio: number }) {
  const percent = Math.max(0, Math.min(100, Math.round(ratio * 100)))
  return (
    <div>
      <div className="flex items-center justify-between text-[10px] uppercase tracking-wider text-muted/70">
        <span>{label}</span>
        <span className="text-muted">{percent}%</span>
      </div>
      <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-panel2">
        <div
          className={cn(
            'h-full rounded-full',
            percent >= 90 ? 'bg-err' : percent >= 70 ? 'bg-warn' : 'bg-ok',
          )}
          style={{ width: `${percent}%` }}
        />
      </div>
      <p className="mt-1 truncate font-mono text-[10px] text-muted" title={value}>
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
/**
 * Brings a host's agentd to this plane's version. agentd the installer set
 * up replaces itself from the release; the desktop app's agentd updates with
 * the app; a development plane has no release, so the command remains.
 */
function AgentdUpgrade({ machine, online, release }: { machine: Machine; online: boolean; release?: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const upgrade = useMutation({
    mutationFn: async () => {
      const finished = await waitForMachineJob((await api.upgradeMachineAgentd(machine.id)).id)
      if (finished.status === 'failed') throw new Error(finished.error ?? 'failed')
      return finished
    },
    // The host restarts and registers again with its new version.
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['machines'] }),
  })
  if ((machine.labels ?? []).includes('desktop')) {
    return <span className="text-muted">{t('machines.upgradeDesktop')}</span>
  }
  if (!release || !online) {
    return (
      <ConnectMachineDialog
        upgrade={machine.name}
        defaultOs={machineOS(machine.labels)}
        trigger={
          <Button size="sm" variant="ghost" className="h-6 text-warn">
            <ArrowUpCircle className="h-3 w-3" /> {t('machines.upgrade')}
          </Button>
        }
      />
    )
  }
  return (
    <>
      <Button size="sm" variant="ghost" className="h-6 text-warn" disabled={upgrade.isPending || upgrade.isSuccess} onClick={() => upgrade.mutate()}>
        <ArrowUpCircle className={cn('h-3 w-3', (upgrade.isPending || upgrade.isSuccess) && 'animate-pulse')} />
        {upgrade.isPending ? t('machines.upgrading') : upgrade.isSuccess ? t('machines.upgradeRestarting') : t('machines.upgradeTo', { version: release })}
      </Button>
      {upgrade.error && <span className="text-err">{errorMessage(upgrade.error)}</span>}
    </>
  )
}
