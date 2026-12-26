import { createContext, useContext } from 'react'

export interface SessionValue {
  host: string
  token: string
  routePending: boolean
  onSignOut: () => void
}

export const SessionContext = createContext<SessionValue | null>(null)

interface Connectivity {
  // The plane does not answer: pages show what they have, and nothing can be done from them.
  offline: boolean
  // Goes up each time it answers again, for pages that load once.
  reconnects: number
}

export const OfflineContext = createContext<Connectivity>({ offline: false, reconnects: 0 })

export function useConnectivity(): Connectivity {
  return useContext(OfflineContext)
}

export function useSession(): SessionValue {
  const value = useContext(SessionContext)
  if (!value) throw new Error('SessionContext is missing')
  return value
}

// Most screens create their client once. Refresh those screens on address
// changes, not the navigator: the terminal rebinds its own client and socket.
// Pairing screens use the same router before a session exists.
export function useScreenKey(name?: string) {
  const session = useContext(SessionContext)
  return name === 'Terminal' ? undefined : session?.host
}
