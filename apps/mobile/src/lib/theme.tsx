import { createContext, useContext, useEffect, useMemo, useState, type PropsWithChildren } from 'react'
import { colorScheme, useColorScheme } from 'nativewind'
import { dark, light, type ThemeColors } from './palette'
import { loadPreference, savePreference } from './preferences'

export { dark, light, type ThemeColors }
export type ThemeMode = 'system' | 'light' | 'dark'

// Corner radii, as the web uses them: 4 tags, 6 buttons and inputs, 8 cards and rows,
// 12 dialogs and sheets, 16 chat bubbles and composers; pills and circles are fully round.

/** A token at reduced opacity, like the web's `bg-err/15`. */
export function tint(hex: string, alpha: number): string {
  const value = hex.replace('#', '')
  const r = parseInt(value.slice(0, 2), 16)
  const g = parseInt(value.slice(2, 4), 16)
  const b = parseInt(value.slice(4, 6), 16)
  return `rgba(${r},${g},${b},${alpha})`
}

interface ThemeValue {
  mode: ThemeMode
  setMode: (mode: ThemeMode) => void
  isDark: boolean
  colors: ThemeColors
}

const ThemeContext = createContext<ThemeValue | null>(null)

export function ThemeProvider({ children }: PropsWithChildren) {
  // React Native's own hook says `unspecified` after a return to System, until the device changes.
  const { colorScheme: scheme } = useColorScheme()
  const [mode, setModeState] = useState<ThemeMode>('system')

  useEffect(() => {
    void loadPreference('theme').then((value) => {
      if (value === 'light' || value === 'dark') {
        setModeState(value)
        colorScheme.set(value)
      }
    })
  }, [])

  const setMode = (next: ThemeMode) => {
    setModeState(next)
    // For class names, and for the system's own dialogs and keyboard.
    colorScheme.set(next)
    void savePreference('theme', next)
  }
  const isDark = mode === 'system' ? scheme !== 'light' : mode === 'dark'
  const colors = isDark ? dark : light
  const value = useMemo(() => ({ mode, setMode, isDark, colors }), [mode, isDark, colors])
  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>
}

export function useTheme(): ThemeValue {
  const value = useContext(ThemeContext)
  if (!value) throw new Error('ThemeProvider is missing')
  return value
}
