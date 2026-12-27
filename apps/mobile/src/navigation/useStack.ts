import { useEffect, useMemo, useRef, useState } from 'react'
import { BackHandler, Keyboard } from 'react-native'
import type { RouteName, RouterValue } from '../lib/RouterContext'

export interface StackEntry {
  id: number
  name: RouteName
  /** The page's own router: its parameters, and a back that closes this page only. */
  router: RouterValue
}

/**
 * A page stack for HarmonyOS, which has no native stack: the pages open over the first one,
 * the router that one uses (lib/RouterContext), and the system back gesture closing the top page.
 */
export function useStack(): { stack: StackEntry[]; router: RouterValue } {
  const [stack, setStack] = useState<StackEntry[]>([])
  const lastId = useRef(0)

  const router = useMemo<RouterValue>(() => {
    const navigate: RouterValue['navigate'] = (name, params) => {
      // The page below stays, so its text field would keep the keyboard open.
      Keyboard.dismiss()
      const id = ++lastId.current
      const back = () => {
        Keyboard.dismiss()
        setStack((current) => current.filter((entry) => entry.id !== id))
      }
      setStack((current) => [...current, { id, name, router: { params, navigate, back } }])
    }
    return { params: undefined, navigate, back: () => undefined }
  }, [])

  const top = stack[stack.length - 1]
  useEffect(() => {
    if (!top) return
    const subscription = BackHandler.addEventListener('hardwareBackPress', () => {
      top.router.back()
      return true
    })
    return () => subscription.remove()
  }, [top])

  return { stack, router }
}
