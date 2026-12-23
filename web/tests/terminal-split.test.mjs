import assert from 'node:assert/strict'
import test from 'node:test'
import { readSplits, withSplit } from '../src/lib/terminal-split.ts'

test('a split belongs to one terminal', () => {
  const splits = withSplit({}, 'a', 'b', ['a', 'b', 'c'])
  assert.deepEqual(withSplit(splits, 'c', 'a', ['a', 'b', 'c']), { a: 'b', c: 'a' })
})

test('parting a pair and closed terminals are forgotten', () => {
  assert.deepEqual(withSplit({ a: 'b', c: 'gone' }, 'a', '', ['a', 'b', 'c']), {})
})

test('a terminal just opened is kept before the list knows it', () => {
  assert.deepEqual(withSplit({}, 'a', 'new', ['a']), { a: 'new' })
})

test('what an earlier version stored is ignored', () => {
  assert.deepEqual(readSplits('term_1'), {})
  assert.deepEqual(readSplits(null), {})
  assert.deepEqual(readSplits('{"a":"b"}'), { a: 'b' })
})
