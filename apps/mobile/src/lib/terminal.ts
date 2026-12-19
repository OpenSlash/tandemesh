import type { Machine, TerminalSession } from './api'

// The Harmony WebView adapter targets API 20+. Older native builds also
// lack the component and pass no SDK level in their root props.
export function supportsTerminalView(os: string, harmonyApi?: string) {
  return os === 'ios' || os === 'android' || (os === 'harmony' && Number(harmonyApi) >= 20)
}

export const canOpenTerminal = (machine: Machine) =>
  machine.status === 'online' && !machine.labels?.includes('terminal=off')

export const terminalEnded = (session: TerminalSession) => ['closed', 'exited'].includes(session.status)

export const keys = [
  ['Esc', '\x1b'], ['Tab', '\t'], ['↑', '\x1b[A'], ['↓', '\x1b[B'], ['←', '\x1b[D'], ['→', '\x1b[C'],
  ['^A', '\x01'], ['^E', '\x05'], ['^R', '\x12'], ['^U', '\x15'], ['^W', '\x17'],
  ['^C', '\x03'], ['^D', '\x04'], ['^L', '\x0c'], ['^Z', '\x1a'], ['Enter', '\r'],
]

export function terminalURL(base: string, id: string, after: number, auto: boolean) {
  const ws = base.replace(/^http/, 'ws').replace(/\/$/, '')
  return `${ws}/api/v1/terminal-sessions/${encodeURIComponent(id)}/ws?mode=${auto ? 'auto' : 'watch'}&after=${after}`
}

// A WebView may still have queued keyboard or layout events from an old grant.
// Only native UI buttons can request control; content can never take over.
export function pageAction(message: Record<string, unknown>, lease: number) {
  if (!lease || message.lease !== lease) return null
  if (message.type === 'input' && typeof message.data === 'string') {
    return { type: 'input', data: message.data, lease }
  }
  if (message.type === 'resize' && typeof message.cols === 'number' && typeof message.rows === 'number') {
    return { type: 'resize', cols: message.cols, rows: message.rows, lease }
  }
  return null
}

// Never silently truncate a command, nor pass pasted escape sequences as keys.
export function pasteIssue(text: string) {
  if (text.length > 32768) return 'terminal.tooLong'
  for (const ch of text) {
    const code = ch.charCodeAt(0)
    if ((code < 32 && !'\r\n\t'.includes(ch)) || (code >= 127 && code <= 159)) return 'terminal.controlChars'
  }
  return null
}

export function terminalPaste(text: string, lease: number, current: number) {
  if (!text || !lease || lease !== current || pasteIssue(text)) return null
  return { type: 'paste', data: text.replace(/\r\n?/g, '\n'), lease }
}
