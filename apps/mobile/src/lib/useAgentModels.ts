import { useEffect, useState } from 'react'
import { ASSISTANT_ROLE, type Agent, type Machine, type TandemeshClient } from './api'
import { modelsOn, type ModelList } from './models'

/** An agent and the models its program offers, for a chat with it. */
export function useAgentModels(client: TandemeshClient, agentId?: string, backend?: string): ModelList & { agent?: Agent } {
  const [read, setRead] = useState<{ agents: Agent[]; machines: Machine[] }>({ agents: [], machines: [] })
  useEffect(() => {
    let cancelled = false
    // Agent lists leave the assistant out unless asked for it.
    Promise.all([client.agents('all'), client.agents('all', ASSISTANT_ROLE), client.machines()])
      .then(([agents, assistants, machines]) => {
        if (!cancelled) setRead({ agents: [...agents.items, ...assistants.items], machines: machines.items })
      })
      .catch(() => {
        // The chat works without a choice of models.
      })
    return () => {
      cancelled = true
    }
  }, [client])
  const agent = read.agents.find((item) => item.id === agentId)
  return { agent, ...modelsOn(read.machines, backend || agent?.backend || '', agent?.machineId) }
}
