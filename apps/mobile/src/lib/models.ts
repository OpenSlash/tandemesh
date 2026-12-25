import type { Machine } from './api'

export interface ModelList {
  models: { id: string; name?: string }[]
  /** What the agent uses unless told otherwise. */
  fallback: string
}

/**
 * The models an agent program offers, as its machine reported them; without a
 * machine, as any that has it did, one that is online first. Empty when none
 * said, such as with an agentd too old to ask.
 */
export function modelsOn(machines: Machine[], runtime: string, machineId?: string): ModelList {
  const hosts = machineId
    ? machines.filter((machine) => machine.id === machineId)
    : [...machines].sort((a, b) => Number(b.status === 'online') - Number(a.status === 'online'))
  for (const host of hosts) {
    const found = host.runtimeDetails?.find((item) => item.id === runtime)
    if (found?.models?.length) return { models: found.models, fallback: found.defaultModel ?? '' }
  }
  return { models: [], fallback: '' }
}

/** The list with chosen in it, though the agent no longer offers it. */
export function withChosen(models: ModelList['models'], chosen: string): ModelList['models'] {
  return !chosen || models.some((model) => model.id === chosen) ? models : [{ id: chosen }, ...models]
}
