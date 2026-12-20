import type { Machine, RuntimeInfo } from './api'

// Only offer interactive CLIs. A launcher may be an ACP-only adapter, and a
// reported CLI path is evidence of installation, not a command to execute.
export function terminalCLIs(machine: Machine | undefined, catalog: RuntimeInfo[]) {
  if (!machine || machine.status !== 'online' || machine.labels?.includes('terminal=off')) return []
  const installed = new Set(machine.runtimeDetails?.filter((r) => r.cli?.trim()).map((r) => r.id))
  return catalog.flatMap(({ id, command, name }) => {
    const shell = command || id
    return installed.has(id) && /^[a-zA-Z0-9][a-zA-Z0-9_-]*$/.test(shell) ? [{ id, name, shell }] : []
  })
}
