import { useQuery } from '@tanstack/react-query'
import { HelpCircle } from 'lucide-react'
import { api, type Machine } from '../lib/api'
import { isLocalHost } from '../lib/hosts'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { AgentIcon, registryIdsByBackend, runtimeNamesById } from './agent-icon'
import { machineOS } from './connect-machine-dialog'
import { Picker, type PickerOption } from './ui/select'

/** The machine's operating system as a small monochrome logo. */
export function OsIcon({ labels, className }: { labels?: string[]; className?: string }) {
  const os = machineOS(labels)
  const cls = cn('h-3.5 w-3.5 shrink-0 text-muted', className)
  if (os === 'macos') {
    return (
      <svg viewBox="0 0 24 24" aria-hidden className={cls} fill="currentColor">
        <path d="M12.152 6.896c-.948 0-2.415-1.078-3.96-1.04-2.04.027-3.91 1.183-4.961 3.014-2.117 3.675-.546 9.103 1.519 12.09 1.013 1.454 2.208 3.09 3.792 3.039 1.52-.065 2.09-.987 3.935-.987 1.831 0 2.35.987 3.96.948 1.637-.026 2.676-1.48 3.676-2.948 1.156-1.688 1.636-3.325 1.662-3.415-.039-.013-3.182-1.221-3.22-4.857-.026-3.04 2.48-4.494 2.597-4.559-1.429-2.09-3.623-2.324-4.39-2.376-2-.156-3.675 1.09-4.61 1.09zM15.53 3.83c.843-1.012 1.4-2.427 1.245-3.83-1.207.052-2.662.805-3.532 1.818-.78.896-1.454 2.338-1.273 3.714 1.338.104 2.715-.688 3.559-1.701" />
      </svg>
    )
  }
  if (os === 'windows') {
    return (
      <svg viewBox="0 0 24 24" aria-hidden className={cls} fill="currentColor">
        <path d="M2 4.5 10.2 3.4v7.9H2zM11.2 3.2 22 1.7v9.6H11.2zM2 12.7h8.2v7.9L2 19.5zM11.2 12.7H22v9.6l-10.8-1.5z" />
      </svg>
    )
  }
  if (os === 'linux') {
    return (
      <svg viewBox="0 0 24 24" aria-hidden className={cls} fill="currentColor" fillRule="evenodd">
        <path d="M12 2c-2.2 0-3.6 1.9-3.6 4.4 0 1.3.3 2.2-.6 3.6C6.5 12 5 14.2 5 16.6c0 1 .3 1.8.8 2.4-.9.4-1.8 1-1.8 1.8 0 1 1.6 1.2 3.4 1.2 1.3 0 2.2-.4 2.8-.8.6.1 1.2.1 1.8.1s1.2 0 1.8-.1c.6.4 1.5.8 2.8.8 1.8 0 3.4-.2 3.4-1.2 0-.8-.9-1.4-1.8-1.8.5-.6.8-1.4.8-2.4 0-2.4-1.5-4.6-2.8-6.6-.9-1.4-.6-2.3-.6-3.6C15.6 3.9 14.2 2 12 2zm-1.6 4a.9.9 0 1 0 0 1.8.9.9 0 0 0 0-1.8zm3.2 0a.9.9 0 1 0 0 1.8.9.9 0 0 0 0-1.8z" />
      </svg>
    )
  }
  return <HelpCircle aria-hidden className={cls} />
}

/** Green while the machine is online, grey otherwise. */
export function StatusDot({ online, className }: { online: boolean; className?: string }) {
  return <span aria-hidden className={cn('h-1.5 w-1.5 shrink-0 rounded-full', online ? 'bg-ok' : 'bg-muted/40', className)} />
}

/** A machine as a picker option: its OS, name and whether it is online. */
export function machineOption(machine: Machine, label: string, offlineHint: string): PickerOption {
  const online = machine.status === 'online'
  return {
    value: machine.id,
    label,
    icon: <OsIcon labels={machine.labels} />,
    hint: online ? undefined : offlineHint,
    trailing: <StatusDot online={online} />,
  }
}

/** Picks a machine; `anyLabel` adds a first option with an empty value. */
export function MachineSelect({
  machines,
  value,
  onChange,
  anyLabel,
  anyValue = '',
  className,
}: {
  machines: Machine[]
  value: string
  onChange: (value: string) => void
  anyLabel?: string
  anyValue?: string
  className?: string
}) {
  const { t } = useI18n()
  const options = machines.map((machine) =>
    machineOption(machine, isLocalHost(machine) ? t('acp.localHost', { name: machine.name }) : machine.name, t('live.offlineStatus')),
  )
  if (anyLabel) options.unshift({ value: anyValue, label: anyLabel })
  return <Picker value={value} options={options} onChange={onChange} className={className} />
}

/** Picks a runtime, each with its registry icon. */
export function RuntimeSelect({
  runtimes,
  machines,
  value,
  onChange,
  className,
}: {
  runtimes: { id: string; name?: string; hint?: string }[]
  machines: Machine[]
  value: string
  onChange: (value: string) => void
  className?: string
}) {
  const { data: catalog } = useQuery({ queryKey: ['runtimes'], queryFn: api.runtimes })
  const registryIds = registryIdsByBackend(catalog?.items ?? [], machines)
  const nameOf = runtimeNamesById(catalog?.items ?? [], machines)
  const options = runtimes.map((runtime) => ({
    value: runtime.id,
    label: nameOf(runtime.id),
    hint: runtime.hint,
    icon: <AgentIcon registryId={registryIds.get(runtime.id)} name={runtime.id} className="h-3.5 w-3.5" />,
  }))
  return <Picker value={value} options={options} onChange={onChange} className={className} />
}
