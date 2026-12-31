import assert from 'node:assert/strict'
import test from 'node:test'
import { lastReply, planSteps, readPlan, sessionChat } from '../src/lib/transcript.ts'

let n = 0
const message = (kind, text, extra = {}) => ({
  id: `m${++n}`, runId: 'r1', role: kind === 'result' ? 'system' : 'assistant', kind, text, ts: n, ...extra,
})

test('results of parallel calls land on the call they answer', () => {
  const entries = sessionChat([
    message('tool', 'slow', { toolCallId: 'a' }),
    message('tool', 'fast', { toolCallId: 'b' }),
    message('result', 'completed: 2', { toolCallId: 'b' }),
    message('message.chunk', 'meanwhile'),
    message('result', 'failed: 1: boom', { toolCallId: 'a' }),
  ])
  assert.deepEqual(entries.map((e) => [e.text, e.result]), [
    ['slow', { status: 'failed', output: '1: boom' }],
    ['fast', { status: 'completed', output: '2' }],
    ['meanwhile', undefined],
  ])
})

test('the same call id in another run is another call', () => {
  const entries = sessionChat([
    message('tool', 'one', { toolCallId: 'a' }),
    message('tool', 'two', { toolCallId: 'a', runId: 'r2' }),
    message('result', 'completed', { toolCallId: 'a' }),
  ])
  assert.deepEqual(entries.map((e) => e.result?.status), ['completed', undefined])
})

test('results without an id go to the call before them', () => {
  const entries = sessionChat([
    message('tool', 'ls'),
    message('result', 'in_progress: a.go'),
    message('result', 'completed'),
    message('message.chunk', 'done'),
    message('result', 'completed'),
    message('result', 'completed: lost'),
  ])
  assert.deepEqual(entries.map((e) => [e.role, e.kind]), [['assistant', 'tool'], ['assistant', 'text'], ['system', 'text']])
  assert.deepEqual(entries[0].result, { status: 'completed', output: 'a.go' })
})

test('streamed pieces join, a repeated message is dropped, and status stays out', () => {
  const first = message('message.chunk', 'Hel')
  const entries = sessionChat([first, first, message('message.chunk', 'lo'), message('thought', 'hm'), message('status', 'running', { role: 'system' })])
  assert.deepEqual(entries.map((e) => [e.kind, e.text]), [['text', 'Hello'], ['thinking', 'hm']])
})

test('a stored message keeps its row id when older pages load above it', () => {
  const asked = message('text', 'fix it', { role: 'user' })
  const before = sessionChat([asked])
  const after = sessionChat([message('text', 'older', { role: 'user' }), asked])
  assert.equal(after[1].id, before[0].id)
  assert.equal(after[1].key, asked.id)
})

test('a later plan replaces the earlier one of its run', () => {
  const entries = sessionChat([
    message('plan', '- [ ] Read'),
    message('message.chunk', 'reading'),
    message('plan', '- [x] Read\n- [-] Fix'),
    message('plan', '- [ ] Other', { runId: 'r2' }),
  ])
  assert.deepEqual(entries.map((e) => e.text), ['- [x] Read\n- [-] Fix', 'reading', '- [ ] Other'])
})

test('the last reply is what the agent said after its last step', () => {
  const entries = sessionChat([
    message('text', 'go', { role: 'user' }),
    message('message.chunk', 'Looking.'),
    message('tool', 'ls'),
    message('message.chunk', 'Done, '),
    message('message.chunk', 'all green.'),
  ])
  assert.equal(lastReply(entries), 'Done, all green.')
  assert.equal(lastReply(sessionChat([message('text', 'hi', { role: 'user' })])), undefined)
})

test('plans read as steps, other text does not', () => {
  assert.deepEqual(readPlan('- [x] Read\n- [-] Fix\n- [ ] Test'), [
    { text: 'Read', status: 'completed' }, { text: 'Fix', status: 'started' }, { text: 'Test', status: 'pending' },
  ])
  assert.equal(readPlan('## Plan\n- [ ] Read'), null)
  assert.deepEqual(planSteps({ steps: [{ text: 'Fix', status: 'in_progress' }, { text: ' ' }] }), [{ text: 'Fix', status: 'started' }])
  assert.deepEqual(planSteps({}), [])
})
