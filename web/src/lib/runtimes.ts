import type { Machine } from './api.ts'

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

/** Ready backends whose CLI says it is not signed in, by machine. */
export function signedOutRuntimes(machines: Machine[]) {
  const ready = readyBackends(machines)
  return ready.flatMap((id) => {
    const on = machines.filter((machine) => runtimeReady(machine, id))
    const out = on.filter((machine) => machine.runtimeDetails?.some((runtime) => runtime.id === id && runtime.signedIn === false))
    // Signed in on one machine, or unknown, is good enough.
    return on.length > 0 && out.length === on.length ? [{ machine: out[0], id }] : []
  })
}

/** Whether some ready backend's CLI says it is signed in. */
export function anySignedIn(machines: Machine[]) {
  return machines.some((machine) =>
    machine.runtimeDetails?.some((runtime) => runtime.signedIn === true && runtimeReady(machine, runtime.id)),
  )
}
