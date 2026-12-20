import test from 'node:test'
import assert from 'node:assert/strict'
import { terminalCLIs } from '../src/lib/terminal-launch.ts'

const catalog = [
  { id: 'codex', name: 'Codex CLI' },
  { id: 'cursor', name: 'Cursor Agent', command: 'cursor-agent' },
  { id: 'gemini', name: 'Gemini' },
]
const machine = {
  status: 'online',
  runtimeDetails: [
    { id: 'codex', status: 'adapter_missing', cli: '/Program Files/bin/codex.exe' },
    { id: 'cursor', status: 'ready', cli: '/bin/cursor-agent' },
    { id: 'gemini', status: 'ready', launcher: 'gemini' },
  ],
}

test('interactive program choices ignore ACP status and use catalog executable names', () => {
  assert.deepEqual(terminalCLIs(machine, catalog), [
    { ...catalog[0], shell: 'codex' }, { id: 'cursor', name: 'Cursor Agent', shell: 'cursor-agent' },
  ])
  assert.deepEqual(terminalCLIs(machine, [{ ...catalog[0], command: 'codex --other' }]), [])
})

test('no choices on another host without a CLI or terminal access', () => {
  for (const change of [{ runtimeDetails: [] }, { labels: ['terminal=off'] }, { status: 'offline' }]) {
    assert.deepEqual(terminalCLIs({ ...machine, ...change }, catalog), [])
  }
})
