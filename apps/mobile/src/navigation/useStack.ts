import { useEffect, useMemo, useState } from 'react'
import { BackHandler } from 'react-native'
import type { RouteName, RouterValue } from '../lib/RouterContext'

export interface RouteState {
  name: RouteName
  params?: Record<string, string>
}

/**
 * A page stack for HarmonyOS, which has no native stack: the router the screens use
 * (lib/RouterContext), and the system back gesture popping the top page.
 */
export function useStack(): { route: RouteState | null; router: RouterValue } {
  const [stack, setStack] = useState<RouteState[]>([])
  const route = stack[stack.length - 1] ?? null

  useEffect(() => {
    if (!route) return
    const subscription = BackHandler.addEventListener('hardwareBackPress', () => {
      setStack((current) => current.slice(0, -1))
      return true
    })
    return () => subscription.remove()
  }, [route])

  const router = useMemo<RouterValue>(
    () => ({
      params: route?.params,
      navigate: (name, params) => setStack((current) => [...current, { name, params }]),
      back: () => setStack((current) => current.slice(0, -1)),
    }),
    [route],
  )
  return { route, router }
}
