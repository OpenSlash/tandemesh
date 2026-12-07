import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { useConnection } from '../components/ConnectionGate'
import { TandemeshClient } from './api'
import { isNetworkError } from './errors'
import { useSession } from './SessionContext'
import { useWorkspace } from './WorkspaceContext'

const POLL_MS = 15000

interface Badges {
  // Unread notifications in the current workspace: the bell.
  unread: number
  // Runs and sessions waiting on the signed-in person: the sessions tab and its filter.
  needsYou: number
  refresh: () => void
}

const BadgesContext = createContext<Badges>({ unread: 0, needsYou: 0, refresh: () => {} })

// One poll for the whole app, so screens that act on an item can refresh the counts at once.
export function BadgesProvider({ children }: { children: ReactNode }) {
  const { host, token } = useSession()
  const { workspace } = useWorkspace()
  const { reportNetworkError } = useConnection()
  const [unread, setUnread] = useState(0)
  const [needsYou, setNeedsYou] = useState(0)
  const [tick, setTick] = useState(0)
  const refresh = useCallback(() => setTick((value) => value + 1), [])

  useEffect(() => {
    const client = new TandemeshClient(host, token)
    let cancelled = false
    const load = async () => {
      try {
        const [result, attention] = await Promise.all([client.notifications(workspace.id, true), client.attention()])
        if (cancelled) return
        setUnread(result.notifications.length)
        setNeedsYou(attention.items.length)
      } catch (error) {
        // Other failures are left to the screens; only a lost connection is everyone's concern.
        if (!cancelled && isNetworkError(error)) reportNetworkError()
      }
    }
    void load()
    const timer = setInterval(() => void load(), POLL_MS)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [host, token, workspace.id, reportNetworkError, tick])

  const value = useMemo(() => ({ unread, needsYou, refresh }), [unread, needsYou, refresh])
  return <BadgesContext.Provider value={value}>{children}</BadgesContext.Provider>
}

export function useBadges(): Badges {
  return useContext(BadgesContext)
}
