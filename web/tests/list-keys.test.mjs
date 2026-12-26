import assert from 'node:assert/strict'
import test from 'node:test'
import { rowAfter, rowAt } from '../src/lib/list-keys.ts'
import { nextReview } from '../src/lib/review-queue.ts'

test('J and K start at an end and stop at the other', () => {
  const ids = ['a', 'b', 'c']
  assert.equal(rowAt(ids, '', 1), 'a')
  assert.equal(rowAt(ids, '', -1), 'c')
  assert.equal(rowAt(ids, 'a', 1), 'b')
  assert.equal(rowAt(ids, 'c', 1), 'c')
  assert.equal(rowAt(ids, 'gone', 1), 'a')
  assert.equal(rowAt([], '', 1), '')
})

test('the next row becomes current when one leaves, or the one before the last', () => {
  assert.equal(rowAfter(['a', 'b', 'c'], 'b'), 'c')
  assert.equal(rowAfter(['a', 'b'], 'b'), 'a')
  assert.equal(rowAfter(['a'], 'a'), '')
})

test('a review leads to the next one, then to those skipped', () => {
  const review = (taskId) => ({ reason: 'review', taskId })
  const items = [{ reason: 'failed', taskId: 'x' }, review('a'), review('b'), review('c')]
  assert.equal(nextReview(items, 'a').taskId, 'b')
  assert.equal(nextReview(items, 'c').taskId, 'a')
  assert.equal(nextReview(items, 'gone').taskId, 'a')
  assert.equal(nextReview([review('a')], 'a'), undefined)
})
