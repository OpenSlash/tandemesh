import type { ITheme } from '@xterm/xterm'

// The terminal sits on the app's panel colour, and its ANSI colours lean on
// the app's own ok/warn/err/info so program output reads as part of the app.
export const TERMINAL_THEMES: Record<'dark' | 'light', ITheme> = {
  dark: {
    background: '#0e0f11',
    foreground: '#e8e8e8',
    cursor: '#e8e8e8',
    cursorAccent: '#0e0f11',
    selectionBackground: 'rgba(212, 214, 218, 0.25)',
    black: '#1e2023',
    red: '#eb5757',
    green: '#4cb782',
    yellow: '#f2c94c',
    blue: '#6aa5ff',
    magenta: '#c792ea',
    cyan: '#5ccfe6',
    white: '#d4d6da',
    brightBlack: '#5c6370',
    brightRed: '#ff7b7b',
    brightGreen: '#6fd39c',
    brightYellow: '#ffd970',
    brightBlue: '#8cbaff',
    brightMagenta: '#dcaaf7',
    brightCyan: '#86e1f0',
    brightWhite: '#ffffff',
  },
  light: {
    background: '#ffffff',
    foreground: '#1b1c1f',
    cursor: '#1b1c1f',
    cursorAccent: '#ffffff',
    selectionBackground: 'rgba(31, 34, 39, 0.15)',
    black: '#24292f',
    red: '#c43c3c',
    green: '#1f8a5b',
    yellow: '#a66a00',
    blue: '#2f6fd1',
    magenta: '#8e44ad',
    cyan: '#0e7c86',
    white: '#6e7781',
    brightBlack: '#57606a',
    brightRed: '#e05252',
    brightGreen: '#26a269',
    brightYellow: '#b8860b',
    brightBlue: '#4a86e8',
    brightMagenta: '#a55bc4',
    brightCyan: '#1497a3',
    brightWhite: '#8c959f',
  },
}

// Programs pick colours for a dark background; on a light one xterm raises
// the contrast of text that would vanish.
export const MIN_CONTRAST: Record<'dark' | 'light', number> = { dark: 1, light: 4.5 }

// Each platform's own monospace first: SF Mono (ui-monospace in WebKit, the
// desktop webview on macOS), Menlo, Cascadia and Consolas on Windows, then
// common Linux faces.
export const TERMINAL_FONT =
  'ui-monospace, "SF Mono", SFMono-Regular, Menlo, "Cascadia Mono", "Cascadia Code", Consolas, "JetBrains Mono", "Noto Sans Mono", "DejaVu Sans Mono", monospace'
