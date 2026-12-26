import { useCallback, useEffect, useState } from 'react'
import { AppState } from 'react-native'
import { clearCache, loadCache } from './cache'
import { clearSession, loadSession, saveSession, type MobileSession } from './session'
import { resumeTailnet } from './tailnet'

// Secure storage can fail for a moment, such as while the phone is still unlocking.
const RETRY_DELAYS_MS = [300, 1000, 2000]

async function loadWithRetries(): Promise<MobileSession | null> {
  for (const delay of RETRY_DELAYS_MS) {
    try {
      return await loadSession()
    } catch {
      await new Promise<void>((resolve) => setTimeout(resolve, delay))
    }
  }
  return loadSession()
}

/** The pairing kept on this phone. 'unreadable' is not 'unpaired': the pairing may still be there. */
export function useSavedSession() {
  const [session, setSession] = useState<MobileSession | null | undefined>(undefined)
  const [unreadable, setUnreadable] = useState(false)

  const load = useCallback(() => {
    setUnreadable(false)
    // Read before the pages, which draw from it.
    loadCache().then(loadWithRetries).then(setSession, () => setUnreadable(true))
  }, [])

  useEffect(() => {
    // The node comes up first so a plane on the tailnet answers the first probe.
    void resumeTailnet()
      .catch(() => undefined) // without the node the other addresses still work
      .then(load)
  }, [load])

  useEffect(() => {
    if (!unreadable) return
    const subscription = AppState.addEventListener('change', (state) => {
      if (state === 'active') load()
    })
    return () => subscription.remove()
  }, [unreadable, load])

  const signOut = useCallback(() => {
    void clearSession()
    void clearCache()
    setUnreadable(false)
    setSession(null)
  }, [])

  const update = useCallback((next: MobileSession) => {
    void saveSession(next)
    setSession(next)
  }, [])

  const pair = useCallback(async (next: MobileSession) => {
    // The code may be another plane's.
    await clearCache()
    await saveSession(next)
    setSession(next)
  }, [])

  return { session, unreadable, retry: load, signOut, update, pair }
}
