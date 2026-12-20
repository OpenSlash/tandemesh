import assert from 'node:assert/strict'
import test from 'node:test'
import { directSelection } from '../src/lib/directSelection.ts'

test('Auto pins the displayed protocol and preserves a valid override', () => {
  assert.deepEqual(directSelection(['native', 'acp'], 'auto'), { mode: 'auto', resolved: 'native' })
  assert.deepEqual(directSelection(['native', 'acp'], 'acp'), { mode: 'acp', resolved: 'acp' })
})

test('a refresh removes unavailable overrides and leaves legacy machines unpinned', () => {
  assert.deepEqual(directSelection(['native'], 'acp'), { mode: 'auto', resolved: 'native' })
  assert.deepEqual(directSelection([], 'native'), { mode: 'auto', resolved: undefined })
})
