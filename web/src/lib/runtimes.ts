import type { Machine } from './api'

/** Whether a machine can run this backend now, not just that its CLI is there. */
export function runtimeReady(machine: Machine, backend: string) {
  if (machine.status !== 'online') return false
  // Older daemons name their agents without details.
  if (!machine.runtimeDetails?.length) return machine.agents.includes(backend)
  return machine.runtimeDetails.some((runtime) => runtime.id === backend && runtime.status === 'ready')
}

/** Backends some online machine can run now, the most common first. */
export function readyBackends(machines: Machine[]) {
  const ready = new Set(
    machines.flatMap((machine) =>
      [...machine.agents, ...(machine.runtimeDetails ?? []).map((runtime) => runtime.id)].filter((id) => runtimeReady(machine, id)),
    ),
  )
  const first = ['claude', 'codex'].filter((id) => ready.has(id))
  return [...first, ...[...ready].filter((id) => !first.includes(id)).sort()]
}
