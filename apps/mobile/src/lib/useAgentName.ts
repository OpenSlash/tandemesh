import { useEffect, useState } from 'react'
import { ASSISTANT_ROLE, TandemeshClient } from './api'
import { useI18n } from './i18n'
import { useSession } from './SessionContext'

// What was last read from a plane, so a screen opens with names at once.
let known: { host: string; names: Map<string, string> } | null = null

/**
 * Names agents for display, whatever workspace they serve, the assistant
 * included. An id that is none of them was deleted, so it reads as that
 * instead of a raw id; runtime names such as "claude" pass through.
 */
export function useAgentName(): (id?: string) => string {
  const { host, token } = useSession()
  const { t } = useI18n()
  const [names, setNames] = useState(known?.host === host ? known.names : null)

  useEffect(() => {
    let cancelled = false
    const client = new TandemeshClient(host, token)
    // Agent lists leave the assistant out unless asked for it.
    Promise.all([client.agents('all'), client.agents('all', ASSISTANT_ROLE)])
      .then((lists) => {
        const next = new Map(lists.flatMap((list) => list.items).map((agent) => [agent.id, agent.name]))
        known = { host, names: next }
        if (!cancelled) setNames(next)
      })
      .catch(() => {
        // Names are extra: the screen works without them.
      })
    return () => {
      cancelled = true
    }
  }, [host, token])

  return (id) => {
    if (!id) return ''
    const name = names?.get(id)
    if (name) return name
    if (!id.startsWith('agt_')) return id
    return names ? t('agents.deleted') : '…'
  }
}
