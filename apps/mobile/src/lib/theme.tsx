import { createContext, useContext, useEffect, useMemo, useState, type PropsWithChildren } from 'react'
import { useColorScheme } from 'react-native'
import { loadPreference, savePreference } from './preferences'

export type ThemeMode = 'system' | 'light' | 'dark'

// Names and values mirror web/src/index.css so the phone, the web panel and the desktop app
// share one palette; themePalette.test.js keeps them equal. fgSoft is the web's fg/80, which it
// writes inline, and faint is its dim.
export interface ThemeColors {
  bg: string
  panel: string
  panel2: string
  line: string
  line2: string
  fg: string
  fgSoft: string
  muted: string
  faint: string
  accent: string
  accent2: string
  action: string
  actionFg: string
  actionBorder: string
  ok: string
  warn: string
  err: string
  info: string
}

export const dark: ThemeColors = {
  bg: '#08090a',
  panel: '#0e0f11',
  panel2: '#141518',
  line: '#1e2023',
  line2: '#2a2d31',
  fg: '#e8e8e8',
  fgSoft: '#c4c6ca',
  muted: '#8a8f98',
  faint: '#7c818a',
  accent: '#d4d6da',
  accent2: '#aeb3ba',
  action: '#151619',
  actionFg: '#f5f5f5',
  actionBorder: '#3a3d42',
  ok: '#4cb782',
  warn: '#f2c94c',
  err: '#eb5757',
  info: '#6aa5ff',
}

export const light: ThemeColors = {
  bg: '#f7f7f8',
  panel: '#ffffff',
  panel2: '#f0f1f4',
  line: '#e4e5e8',
  line2: '#d6d8dd',
  fg: '#1b1c1f',
  fgSoft: '#3d4046',
  muted: '#565e70',
  faint: '#646d80',
  accent: '#1f2227',
  accent2: '#4b5058',
  action: '#111214',
  actionFg: '#ffffff',
  actionBorder: '#111214',
  ok: '#1f8a5b',
  warn: '#a66a00',
  err: '#c43c3c',
  info: '#2f6fd1',
}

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
  const scheme = useColorScheme()
  const [mode, setModeState] = useState<ThemeMode>('system')

  useEffect(() => {
    void loadPreference('theme').then((value) => {
      if (value === 'system' || value === 'light' || value === 'dark') setModeState(value)
    })
  }, [])

  const setMode = (next: ThemeMode) => {
    setModeState(next)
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
