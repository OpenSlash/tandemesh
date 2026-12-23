import assert from 'node:assert/strict'
import test from 'node:test'
import { afterClosing, keepAlive, readTabs, terminalNumbers, withTab } from '../src/lib/direct-tabs.ts'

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

test('a terminal left behind stays built until its tab closes', () => {
  assert.deepEqual(keepAlive(['a'], ['b', ''], new Set(['a', 'b'])), ['b', 'a'])
  assert.deepEqual(keepAlive(['b', 'a'], ['b', ''], new Set(['b'])), ['b'])
  assert.deepEqual(keepAlive(['a'], ['', ''], new Set(['a'])), ['a'])
})

test('only the latest used terminals stay built', () => {
  const all = ['1', '2', '3', '4', '5', '6', '7']
  const alive = keepAlive(['6', '5', '4', '3', '2', '1'], ['7', ''], new Set(all))
  assert.deepEqual(alive, ['7', '6', '5', '4', '3', '2'])
})

test('terminals in the same folder are numbered from the second on', () => {
  const at = (id, cwd, machineId = 'm') => ({ id, cwd, machineId })
  const numbers = terminalNumbers([at('t3', '/a'), at('t1', '/a'), at('t2', '/b'), at('t4', '/a', 'n')])
  assert.deepEqual([...numbers], [['t3', 2]])
})
