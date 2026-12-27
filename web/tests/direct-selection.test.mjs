import assert from 'node:assert/strict'
import test from 'node:test'
import { directModes } from '../src/lib/directSelection.ts'

test('a terminal comes first where the CLI is installed, then the chats', () => {
  const runtime = { status: 'ready', directTransports: ['native', 'acp'] }
  assert.deepEqual(directModes(runtime, true), { modes: ['terminal', 'native', 'acp'], mode: 'terminal' })
  assert.deepEqual(directModes(runtime, true, 'acp').mode, 'acp')
  assert.deepEqual(directModes(runtime, false), { modes: ['native', 'acp'], mode: 'native' })
  assert.deepEqual(directModes({ status: 'missing' }, true), { modes: ['terminal'], mode: 'terminal' })
})

test('a refresh drops a choice that is gone, and an older plane picks the protocol itself', () => {
  assert.deepEqual(directModes({ status: 'ready', directTransports: ['native'] }, false, 'terminal').mode, 'native')
  assert.deepEqual(directModes({ status: 'ready' }, true), { modes: [], mode: undefined })
})
