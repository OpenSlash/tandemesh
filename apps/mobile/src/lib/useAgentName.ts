import { useEffect, useState } from 'react'
import { registryIds } from '../components/HostIcons'
import { ASSISTANT_ROLE, TandemeshClient } from './api'
import { useI18n } from './i18n'
import { useSession } from './SessionContext'

interface Known {
  host: string
  names: Map<string, string>
  /** The runtime each agent works on, with its icon in the ACP Registry. */
  runtimes: Map<string, { name: string; registryId?: string }>
}

// What was last read from a plane, so a screen opens with names at once.
let known: Known | null = null
let reading: { host: string; at: number; result: Promise<Known> } | null = null

// A list asks once for all its rows.
const FRESH_MS = 10000

function read(host: string, token: string): Promise<Known> {
  if (reading?.host === host && Date.now() - reading.at < FRESH_MS) return reading.result
  const client = new TandemeshClient(host, token)
  const result = names(client).then((next) => (known = { host, ...next }))
  reading = { host, at: Date.now(), result }
  result.catch(() => {
    reading = null
  })
  return result
}

function names(client: TandemeshClient): Promise<Omit<Known, 'host'>> {
  return Promise.all([
    // Agent lists leave the assistant out unless asked for it.
    client.agents('all'),
    client.agents('all', ASSISTANT_ROLE),
    // Icons are extra: names must not wait on them to work.
    client.machines().catch(() => ({ items: [] })),
  ]).then(([agents, assistants, machines]) => {
    const all = [...agents.items, ...assistants.items]
    const icons = registryIds(machines.items)
    return {
      names: new Map(all.map((agent) => [agent.id, agent.name])),
      runtimes: new Map(all.map((agent) => [agent.id, { name: agent.backend, registryId: icons.get(agent.backend) }])),
    }
  })
}

function useKnown(): Known | null {
  const { host, token } = useSession()
  const [current, setCurrent] = useState(known?.host === host ? known : null)
  useEffect(() => {
    let cancelled = false
    if (!current) {
      names(new TandemeshClient(host, token).saved)
        .then((kept) => {
          if (!cancelled) setCurrent((now) => now ?? { host, ...kept })
        })
        .catch(() => {
          // Nothing kept: names come with the plane's answer.
        })
    }
    read(host, token)
      .then((next) => {
        if (!cancelled) setCurrent(next)
      })
      .catch(() => {
        // Names are extra: the screen works without them.
      })
    return () => {
      cancelled = true
    }
  }, [host, token]) // eslint-disable-line react-hooks/exhaustive-deps
  return current
}

/**
 * Names agents for display, whatever workspace they serve, the assistant
 * included. An id that is none of them was deleted, so it reads as that
 * instead of a raw id; runtime names such as "claude" pass through.
 */
export function useAgentName(): (id?: string) => string {
  const { t } = useI18n()
  const names = useKnown()?.names
  return (id) => {
    if (!id) return ''
    const name = names?.get(id)
    if (name) return name
    if (!id.startsWith('agt_')) return id
    return names ? t('agents.deleted') : '…'
  }
}

/** The runtime an agent works on; nothing for one that was deleted. */
export function useAgentRuntime(id?: string) {
  const current = useKnown()
  return id ? current?.runtimes.get(id) : undefined
}
