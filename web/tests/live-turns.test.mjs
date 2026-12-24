import assert from 'node:assert/strict'
import test from 'node:test'
import { toThreadMessage, toTurns } from '../src/lib/live-turns.ts'

let n = 0
const entry = (role, kind, text = '', extra = {}) => ({ id: ++n, role, kind, text, ...extra })
const activity = (kind) => entry('assistant', 'activity', JSON.stringify({ id: `a${n}`, revision: 1, source: 'codex', kind, title: 'ls', status: 'completed' }))
const types = (turn) => toThreadMessage(turn).content.map((part) => part.type)

test('groups what the agent did between two user messages', () => {
  const turns = toTurns([entry('user', 'text', 'fix it'), entry('system', 'turn-start'), entry('assistant', 'thinking', 'hm'), activity('tool'),
    activity('plan'), entry('assistant', 'text', 'done'), entry('user', 'text', 'thanks')], false, undefined, [])
  assert.equal(turns.length, 3)
  assert.deepEqual(types(turns[1]), ['reasoning', 'tool-call', 'data-activity', 'text'])
})

test('keeps the turns that did not change', () => {
  const messages = [entry('user', 'text', 'a'), entry('assistant', 'text', 'b'), entry('user', 'text', 'c'), entry('assistant', 'text', 'd')]
  const before = toTurns(messages, true, undefined, [])
  const after = toTurns([...messages.slice(0, 3), { ...messages[3], text: 'de' }], true, undefined, before)
  assert.deepEqual(after.map((turn, i) => turn === before[i]), [true, true, true, false])
})

test('asks once, for the latest request, when an agent reuses its id', () => {
  const ask = () => entry('permission', 'permission', 'rm x', { requestId: '0' })
  const messages = [ask(), entry('user', 'text', 'again'), ask(), ask()]
  const parts = toTurns(messages, true, '0', []).flatMap((turn) => toThreadMessage(turn).content)
  assert.deepEqual(parts.map((part) => Boolean(part.approval)), [false, false, true])
})

test('a request nobody here can answer is a note', () => {
  const [turn] = toTurns([entry('permission', 'permission', 'rm x', { requestId: '0' })], true, undefined, [])
  assert.deepEqual(types(turn), ['data-permission'])
})

test('shows a request from the history once when it is sent again, and keeps two that wait together', () => {
  const ask = (requestId) => entry('permission', 'permission', 'rm x', { requestId })
  assert.equal(toTurns([ask(), ask('0')], true, '0', [])[0].entries.length, 1)
  assert.equal(toTurns([ask('0'), ask('1')], true, '0', [])[0].entries.length, 2)
})
