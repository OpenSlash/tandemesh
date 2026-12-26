import type { ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api } from '../lib/api'
import { useAgentName } from '../lib/agent-label'
import { cn } from '../lib/utils'
import { AgentIcon, registryIdsByBackend } from './agent-icon'
import { Picker } from './ui/select'

/**
 * The icon of the runtime an agent works on. Nothing, or the fallback, for an
 * agent that was deleted. A runtime's own name, such as "claude", gets that runtime's icon.
 */
export function AgentRuntimeIcon({ id, className, fallback = null }: { id?: string; className?: string; fallback?: ReactNode }) {
  const { data: agents } = useQuery({ queryKey: ['agents', 'all'], queryFn: () => api.agents('all') })
  const { data: assistant } = useQuery({ queryKey: ['assistant'], queryFn: api.assistant })
  const { data: catalog } = useQuery({ queryKey: ['runtimes'], queryFn: api.runtimes })
  const { data: machines } = useQuery({ queryKey: ['machines'], queryFn: api.machines })
  const registryIds = registryIdsByBackend(catalog?.items ?? [], machines?.items ?? [])
  const agent = agents?.items.find((a) => a.id === id) ?? (assistant?.agent?.id === id ? assistant?.agent : undefined)
  const runtime = agent?.backend ?? (id && (registryIds.has(id) || catalog?.items.some((r) => r.id === id)) ? id : undefined)
  if (!runtime) return fallback
  return <AgentIcon registryId={registryIds.get(runtime)} name={runtime} className={cn('h-[1.15em] w-[1.15em]', className)} />
}

/** An agent as every list shows it: its runtime's icon and its name. */
export function AgentName({ id, className }: { id?: string; className?: string }) {
  const agentName = useAgentName()
  return (
    <span className={cn('inline-flex min-w-0 max-w-full items-center gap-1.5 align-bottom', className)}>
      <AgentRuntimeIcon id={id} />
      <span className="truncate">{agentName(id)}</span>
    </span>
  )
}

/** Picks an agent. The one picked shows even when it is not among the choices. */
export function AgentSelect({
  ids,
  value,
  onChange,
  empty,
  ...rest
}: {
  ids: string[]
  value: string
  onChange: (id: string) => void
  /** Labels the choice of no agent, which is offered only then. */
  empty?: string
  className?: string
  size?: 'md' | 'sm'
  name?: string
}) {
  const agentName = useAgentName()
  const options = [...new Set([...(value && !ids.includes(value) ? [value] : []), ...ids])].map((id) => ({
    value: id,
    label: agentName(id),
    icon: <AgentRuntimeIcon id={id} className="h-3.5 w-3.5" />,
  }))
  return (
    <Picker
      {...rest}
      value={value}
      onChange={(id) => id !== value && onChange(id)}
      options={empty === undefined ? options : [{ value: '', label: empty, icon: undefined }, ...options]}
    />
  )
}
