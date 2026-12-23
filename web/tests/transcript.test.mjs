import assert from 'node:assert/strict'
import test from 'node:test'
import { groupSteps, planSteps, readPlan, transcriptEntries } from '../src/lib/transcript.ts'

let n = 0
const message = (kind, text, extra = {}) => ({
  id: `m${++n}`, runId: 'r1', role: kind === 'result' ? 'system' : 'assistant', kind, text, ts: n, ...extra,
})

test('results of parallel calls land on the call they answer', () => {
  const entries = transcriptEntries([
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
  const entries = transcriptEntries([
    message('tool', 'one', { toolCallId: 'a' }),
    message('tool', 'two', { toolCallId: 'a', runId: 'r2' }),
    message('result', 'completed', { toolCallId: 'a' }),
  ])
  assert.deepEqual(entries.map((e) => e.result?.status), ['completed', undefined])
})

test('results without an id go to the call before them', () => {
  const entries = transcriptEntries([
    message('tool', 'ls'),
    message('result', 'in_progress: a.go'),
    message('result', 'completed'),
    message('message.chunk', 'done'),
    message('result', 'completed'),
    message('result', 'completed: lost'),
  ])
  assert.deepEqual(entries.map((e) => e.kind), ['tool', 'message.chunk', 'result'])
  assert.deepEqual(entries[0].result, { status: 'completed', output: 'a.go' })
})

test('streamed pieces join and a repeated message is dropped', () => {
  const first = message('message.chunk', 'Hel')
  const entries = transcriptEntries([first, first, message('message.chunk', 'lo'), message('thought', 'hm')])
  assert.deepEqual(entries.map((e) => [e.kind, e.text]), [['message.chunk', 'Hello'], ['thinking', 'hm']])
})

test('a later plan replaces the earlier one of its run', () => {
  const entries = transcriptEntries([
    message('plan', '- [ ] Read'),
    message('message.chunk', 'reading'),
    message('plan', '- [x] Read\n- [-] Fix'),
    message('plan', '- [ ] Other', { runId: 'r2' }),
  ])
  assert.deepEqual(entries.map((e) => e.text), ['- [x] Read\n- [-] Fix', 'reading', '- [ ] Other'])
})

test('plans read as steps, other text does not', () => {
  assert.deepEqual(readPlan('- [x] Read\n- [-] Fix\n- [ ] Test'), [
    { text: 'Read', status: 'completed' }, { text: 'Fix', status: 'started' }, { text: 'Test', status: 'pending' },
  ])
  assert.equal(readPlan('## Plan\n- [ ] Read'), null)
  assert.deepEqual(planSteps({ steps: [{ text: 'Fix', status: 'in_progress' }, { text: ' ' }] }), [{ text: 'Fix', status: 'started' }])
  assert.deepEqual(planSteps({}), [])
})

test('three tool calls in a row fold with the thoughts between them', () => {
  const entry = (kind, text = kind) => ({ id: text, role: 'assistant', kind, text })
  const activity = (kind) => entry('activity', JSON.stringify({ id: 'a', revision: 1, source: 'acp', kind, title: 'ls', status: 'started' }))
  const shape = (entries) => groupSteps(entries).map((item) => (Array.isArray(item) ? item.length : item.kind))
  assert.deepEqual(shape([entry('tool'), entry('thinking'), entry('tool'), entry('tool'), entry('message.chunk'), entry('tool')]), [4, 'message.chunk', 'tool'])
  assert.deepEqual(shape([entry('tool'), entry('tool'), entry('thinking')]), ['tool', 'tool', 'thinking'])
  assert.deepEqual(shape([activity('tool'), activity('test'), activity('tool'), activity('plan')]), [3, 'activity'])
})
