import { groupSessionMessages, readPlan } from '../src/lib/messages'

let n = 0
const message = (kind: string, text: string, extra: { toolCallId?: string; runId?: string } = {}) => ({
  id: `m${++n}`, runId: 'r1', role: kind === 'result' ? 'system' : 'assistant', kind, text, ts: n, ...extra,
})

test('a tool shows how it ended, whatever order the results came in', () => {
  const out = groupSessionMessages([
    message('tool', 'slow', { toolCallId: 'a' }),
    message('tool', 'fast', { toolCallId: 'b' }),
    message('result', 'completed: 2', { toolCallId: 'b' }),
    message('result', 'failed: 1', { toolCallId: 'a' }),
  ])
  expect(out.map((m) => [m.text, m.outcome])).toEqual([['slow', 'failed'], ['fast', 'completed']])
})

test('the same command run twice stays twice, a replayed one does not', () => {
  const out = groupSessionMessages([
    message('tool', 'go test', { toolCallId: 'a' }),
    message('tool', 'go test', { toolCallId: 'b' }),
    message('tool', 'go test', { toolCallId: 'a', runId: 'r2' }),
  ])
  expect(out.map((m) => m.toolCallId)).toEqual(['a', 'b'])
})

test('a later plan replaces the earlier one of its run', () => {
  const out = groupSessionMessages([message('plan', '- [ ] Read'), message('message.chunk', 'ok'), message('plan', '- [x] Read')])
  expect(out.map((m) => m.text)).toEqual(['- [x] Read', 'ok'])
  expect(readPlan(out[0].text)).toEqual([{ text: 'Read', status: 'completed' }])
  expect(readPlan('## Plan')).toBeNull()
})
