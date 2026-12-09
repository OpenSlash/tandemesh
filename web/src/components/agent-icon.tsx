import { cn } from '../lib/utils'

/**
 * An agent's icon from the ACP Registry, served through the plane. Registry
 * icons are single-colour SVGs, so they are drawn as a mask over the current
 * text colour and follow the theme. Agents outside the registry get an
 * initial instead.
 */
export function AgentIcon({ registryId, name, className }: { registryId?: string; name: string; className?: string }) {
  if (!registryId) return <InitialIcon name={name} className={className} />
  const iconUrl = `/api/v1/acp/icons/${encodeURIComponent(registryId)}`
  return (
    <span
      aria-hidden
      className={cn('inline-block h-4 w-4 shrink-0 bg-current', className)}
      style={{
        maskImage: `url(${iconUrl})`,
        WebkitMaskImage: `url(${iconUrl})`,
        maskRepeat: 'no-repeat',
        WebkitMaskRepeat: 'no-repeat',
        maskPosition: 'center',
        WebkitMaskPosition: 'center',
        maskSize: 'contain',
        WebkitMaskSize: 'contain',
      }}
    />
  )
}

/**
 * A name's initial drawn as a glyph filling the same box as an icon, so a
 * list lines up whether or not each entry has a real icon.
 */
export function InitialIcon({ name, className }: { name: string; className?: string }) {
  return (
    <svg aria-hidden viewBox="0 0 16 16" className={cn('inline-block h-4 w-4 shrink-0', className)}>
      <text
        x="8"
        y="13.2"
        textAnchor="middle"
        fontSize="15"
        fontWeight="700"
        fill="currentColor"
        style={{ fontFamily: 'ui-sans-serif, system-ui, sans-serif' }}
      >
        {name.slice(0, 1).toUpperCase()}
      </text>
    </svg>
  )
}

/**
 * Maps backend ids to the registry agent whose icon represents them: catalog
 * backends via their registry alias, registry-only backends via the hosts
 * that installed them.
 */
export function registryIdsByBackend(
  catalog: { id: string; registryId?: string }[],
  machines: { runtimeDetails?: { id: string; registryId?: string }[] }[],
): Map<string, string> {
  const out = new Map<string, string>()
  for (const machine of machines) {
    for (const status of machine.runtimeDetails ?? []) {
      if (status.registryId) out.set(status.id, status.registryId)
    }
  }
  for (const runtime of catalog) {
    if (runtime.registryId) out.set(runtime.id, runtime.registryId)
  }
  return out
}

/** Official runtime names, from the ACP catalog and what hosts report; falls back to the id. */
export function runtimeNamesById(
  catalog: { id: string; name?: string }[],
  machines: { runtimeDetails?: { id: string; name?: string }[] }[],
): (id: string) => string {
  const out = new Map<string, string>()
  for (const machine of machines) {
    for (const status of machine.runtimeDetails ?? []) {
      if (status.name) out.set(status.id, status.name)
    }
  }
  for (const runtime of catalog) {
    if (runtime.name) out.set(runtime.id, runtime.name)
  }
  return (id) => out.get(id) ?? id
}
