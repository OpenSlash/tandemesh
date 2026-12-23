import assert from 'node:assert/strict'
import test from 'node:test'
import { afterClosing, readTabs, withTab } from '../src/lib/direct-tabs.ts'

test('opening something already open adds no second tab', () => {
  assert.deepEqual(withTab(['a', 'b'], 'a'), ['a', 'b'])
  assert.deepEqual(withTab(['a'], 'b'), ['a', 'b'])
  assert.deepEqual(withTab(['a'], ''), ['a'])
})

test('closing a tab shows its neighbour', () => {
  assert.equal(afterClosing(['a', 'b', 'c'], 'b'), 'c')
  assert.equal(afterClosing(['a', 'b'], 'b'), 'a')
  assert.equal(afterClosing(['a'], 'a'), '')
})

test('no tabs left differs from never having had any', () => {
  assert.deepEqual(readTabs('[]'), [])
  assert.equal(readTabs(null), null)
  assert.equal(readTabs('not json'), null)
})
