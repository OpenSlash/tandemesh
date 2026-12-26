import type { Machine, TerminalSession } from '../src/lib/api'
import { terminalCLIs, terminalGroups, terminalSummary } from '../src/lib/terminalList'

const host: Machine = {
  id: 'one', name: 'Studio', status: 'online', runtimeDetails: [
    { id: 'codex', name: 'Codex CLI', status: 'adapter_missing', cli: '/Program Files/bin/codex.exe' },
    { id: 'cursor', name: 'Cursor Agent', status: 'ready', cli: '/bin/cursor-agent' },
    { id: 'gemini', name: 'Gemini', status: 'ready', launcher: 'gemini' },
  ],
}
const catalog = [
  { id: 'codex', name: 'Codex CLI' }, { id: 'cursor', name: 'Cursor Agent', command: 'cursor-agent' },
  { id: 'gemini', name: 'Gemini' },
]
const shell: TerminalSession = {
  id: '1', machineId: 'one', workspaceId: 'ws', shell: '', status: 'running', cols: 80, rows: 25,
}

test('offer detected CLIs independent of ACP and use only catalog executable names', () => {
  expect(terminalCLIs(host, catalog)).toEqual([
    { ...catalog[0], shell: 'codex' }, { id: 'cursor', name: 'Cursor Agent', shell: 'cursor-agent' },
  ])
  expect(terminalCLIs(host, [{ ...catalog[0], command: 'codex --other' }])).toEqual([])
})

test('never carry a launch choice to a disallowed or CLI-less host', () => {
  expect(terminalCLIs({ ...host, labels: ['terminal=off'] }, catalog)).toEqual([])
  expect(terminalCLIs({ ...host, status: 'offline' }, catalog)).toEqual([])
  expect(terminalCLIs({ ...host, runtimeDetails: [] }, catalog)).toEqual([])
})

test('group by machine, keep missing machines visible and put running terminals first', () => {
  const old = { ...shell, id: 'old', status: 'closed' }
  const other = { ...shell, id: '2', machineId: 'unknown' }
  expect(terminalGroups([old, other, shell], [host])).toEqual([
    { id: 'one', name: 'Studio', rows: [shell, old] }, { id: 'unknown', name: 'unknown', rows: [other] },
  ])
})

test('prefer blocked programs to working ones, but never flag an ended shell as waiting', () => {
  const busy: TerminalSession = { ...shell, programStatus: [{ state: 'working' }, { state: 'blocked', app: 'editor' }] }
  expect(terminalSummary(busy)).toEqual({ title: 'editor', state: 'blocked', ended: false })
  expect(terminalSummary({ ...busy, status: 'exited' }).state).toBe('ended')
})

test('a name the user gave a terminal comes before its program', () => {
  expect(terminalSummary({ ...shell, name: 'dev server', programStatus: [{ state: 'working', app: 'codex' }] }).title).toBe('dev server')
})
