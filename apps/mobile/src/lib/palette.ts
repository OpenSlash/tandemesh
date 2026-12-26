// Read by tailwind.config.ts as well, so it must not import anything of the app.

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
  bg: '#121316',
  panel: '#1a1c20',
  panel2: '#26292f',
  line: '#2a2d33',
  line2: '#3b3f47',
  fg: '#e8e8e8',
  fgSoft: '#c4c6ca',
  muted: '#9ba0aa',
  faint: '#8d929c',
  accent: '#e8e8e8',
  accent2: '#6aa5ff',
  action: '#ededee',
  actionFg: '#111214',
  actionBorder: '#ededee',
  ok: '#4cb782',
  warn: '#f2c94c',
  err: '#f06a6a',
  info: '#6aa5ff',
}

export const light: ThemeColors = {
  bg: '#ffffff',
  panel: '#ffffff',
  panel2: '#e9ebf0',
  line: '#e4e5e8',
  line2: '#d3d6dc',
  fg: '#1b1c1f',
  fgSoft: '#3d4046',
  muted: '#565e70',
  faint: '#5f6779',
  accent: '#1b1c1f',
  accent2: '#2563c9',
  action: '#111214',
  actionFg: '#ffffff',
  actionBorder: '#111214',
  ok: '#1a7649',
  warn: '#8f5b00',
  err: '#c03535',
  info: '#2563c9',
}
