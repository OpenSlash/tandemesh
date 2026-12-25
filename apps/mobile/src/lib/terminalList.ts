import type { Machine, RuntimeCatalogEntry, TerminalProgram, TerminalSession } from './api'
import { canOpenTerminal, terminalEnded } from './terminal'

// Only use a catalog executable name. A machine's CLI path confirms presence,
// not a command to interpolate; ACP launchers do not run interactive sessions.
export function terminalCLIs(machine: Machine | undefined, catalog: RuntimeCatalogEntry[]) {
  if (!machine || !canOpenTerminal(machine)) return []
  const installed = new Set(machine.runtimeDetails?.filter((r) => r.cli?.trim()).map((r) => r.id))
  return catalog.flatMap(({ id, command, name }) => {
    const shell = command || id
    return installed.has(id) && /^[a-zA-Z0-9][a-zA-Z0-9_-]*$/.test(shell) ? [{ id, name, shell }] : []
  })
}

const priority: TerminalProgram['state'][] = ['blocked', 'error', 'working', 'done', 'idle']

export function terminalSummary(session: TerminalSession) {
  const program = priority.map((state) => session.programStatus?.find((p) => p.state === state)).find(Boolean)
  const ended = terminalEnded(session)
  const state = ended ? 'ended' : session.status === 'pending' ? 'starting' : program?.state ?? 'running'
  const title = session.name || program?.app || program?.title || session.shell
  return { state, title, ended } as const
}

export function terminalGroups(sessions: TerminalSession[], hosts: Machine[]) {
  const groups = new Map<string, TerminalSession[]>()
  for (const session of sessions) {
    const group = groups.get(session.machineId) ?? []
    group.push(session)
    groups.set(session.machineId, group)
  }
  return Array.from(groups, ([id, rows]) => ({
    id, name: hosts.find((host) => host.id === id)?.name ?? id,
    // Stable within each section: newest first, as returned by the plane.
    rows: rows.sort((a, b) => Number(terminalEnded(a)) - Number(terminalEnded(b))),
  }))
}
