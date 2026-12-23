import assert from 'node:assert/strict'
import test from 'node:test'
import { anySignedIn, signedOutRuntimes } from '../src/lib/runtimes.ts'

const machine = (id, ...runtimes) => ({
  id,
  status: 'online',
  agents: [],
  runtimeDetails: runtimes.map(([name, status, signedIn]) => ({ id: name, status, signedIn })),
})

test('a signed-out agent is named even beside one that cannot tell', () => {
  const machines = [machine('a', ['codex', 'ready', false], ['gemini', 'ready'])]
  assert.deepEqual(signedOutRuntimes(machines).map((entry) => entry.id), ['codex'])
  assert.equal(anySignedIn(machines), false)
})

test('signed in on one machine is good enough', () => {
  const machines = [machine('a', ['codex', 'ready', false]), machine('b', ['codex', 'ready', true])]
  assert.deepEqual(signedOutRuntimes(machines), [])
  assert.equal(anySignedIn(machines), true)
})

test('a CLI without its adapter does not count as signed in', () => {
  assert.equal(anySignedIn([machine('a', ['claude', 'adapter-missing', true])]), false)
})
