import { createContext, useCallback, useContext, useEffect, useRef, useState, type PropsWithChildren } from 'react'
import { AppState } from 'react-native'
import { setScreenAwake } from './device'
import { loadPreference, savePreference } from './preferences'

export const awakeModes = ['system', 'terminal', 'working', 'always'] as const
export type AwakeMode = typeof awakeModes[number]
const preference = 'display.keepAwake'

interface AwakeContextValue {
  mode: AwakeMode
  select: (mode: AwakeMode) => void
  request: () => () => void
}

const AwakeContext = createContext<AwakeContextValue>({
  mode: 'system', select: () => {}, request: () => () => {},
})
export const useAwakeSettings = () => useContext(AwakeContext)

export function KeepAwakeProvider({ children }: PropsWithChildren) {
  const [mode, setMode] = useState<AwakeMode>('system')
  const [foreground, setForeground] = useState(AppState.currentState === 'active')
  const [requests, setRequests] = useState(0)
  const changed = useRef(false)
  useEffect(() => {
    let mounted = true
    const listener = AppState.addEventListener('change', state => setForeground(state === 'active'))
    void loadPreference(preference).then(value => {
      if (!mounted || changed.current) return
      setMode(awakeModes.find(m => m === value) ?? 'system')
    })
    return () => { mounted = false; listener.remove() }
  }, [])
  const select = (value: AwakeMode) => {
    changed.current = true
    setMode(value)
    void savePreference(preference, value)
  }
  // A modal and a terminal can briefly overlap during navigation. A departing
  // screen must only release its own request, never another screen's.
  const request = useCallback(() => {
    setRequests(n => n + 1)
    return () => setRequests(n => n - 1)
  }, [])
  const enabled = foreground && (mode === 'always' || requests > 0)
  useEffect(() => {
    if (!enabled) return
    setScreenAwake(true)
    return () => setScreenAwake(false)
  }, [enabled])
  return <AwakeContext.Provider value={{ mode, select, request }}>{children}</AwakeContext.Provider>
}

export function useAwakeRequest(enabled: boolean) {
  const { request } = useAwakeSettings()
  useEffect(() => enabled ? request() : undefined, [enabled, request])
}

export function useTerminalAwake(controlling: boolean) {
  const { mode } = useAwakeSettings()
  const [override, setOverride] = useState<boolean>()
  useEffect(() => { setOverride(undefined) }, [controlling, mode])
  const enabled = override ?? (mode === 'terminal' || mode === 'working')
  useAwakeRequest(controlling && enabled)
  return { enabled, toggle: mode === 'always' ? undefined : () => setOverride(!enabled) }
}
