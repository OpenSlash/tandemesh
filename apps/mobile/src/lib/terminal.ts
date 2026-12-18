import type { Machine, TerminalSession } from './api'

export const canOpenTerminal = (machine: Machine) =>
  machine.status === 'online' && !machine.labels?.includes('terminal=off')

export const terminalEnded = (session: TerminalSession) => ['closed', 'exited'].includes(session.status)

export const keys = [
  ['Esc', '\x1b'], ['Tab', '\t'], ['↑', '\x1b[A'], ['↓', '\x1b[B'], ['←', '\x1b[D'], ['→', '\x1b[C'],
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
