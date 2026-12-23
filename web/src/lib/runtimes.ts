import type { Machine } from './api'

/** Whether a machine can run this backend now, not just that its CLI is there. */
export function runtimeReady(machine: Machine, backend: string) {
  const detail = machine.runtimeDetails?.find((runtime) => runtime.id === backend)
  return detail ? detail.status === 'ready' : machine.agents.includes(backend)
}

/** Backends some online machine can run now, the most common first. */
export function readyBackends(machines: Machine[]) {
  const ready = new Set(
    machines
      .filter((machine) => machine.status === 'online')
      .flatMap((machine) =>
        [...machine.agents, ...(machine.runtimeDetails ?? []).map((runtime) => runtime.id)].filter((id) => runtimeReady(machine, id)),
      ),
  )
  const first = ['claude', 'codex'].filter((id) => ready.has(id))
  return [...first, ...[...ready].filter((id) => !first.includes(id)).sort()]
}
