import { joinChunks, toThreadMessage, toTurns, type LiveMessage } from '../src/lib/liveTurns'

let n = 0
const entry = (role: LiveMessage['role'], kind: LiveMessage['kind'], text = '', requestId?: string): LiveMessage => ({ id: ++n, role, kind, text, requestId })
const activity = (kind: string) => entry('assistant', 'activity', JSON.stringify({ id: `a${n}`, revision: 1, source: 'codex', kind, title: 'ls', status: 'completed' }))
type Parts = { type: string; approval?: unknown }[]
const parts = (turn: ReturnType<typeof toTurns>[number]) => toThreadMessage(turn).content as unknown as Parts
const types = (turn: ReturnType<typeof toTurns>[number]) => parts(turn).map(part => part.type)

test('groups what the agent did between two user messages, without marks and command output', () => {
  const turns = toTurns([entry('user', 'text', 'fix it'), entry('system', 'turn-start'), entry('assistant', 'thinking', 'hm'), activity('tool'),
    entry('system', 'text', '<local-command-stdout>go.mod</local-command-stdout>'), activity('tool'), activity('plan'), entry('system', 'error', 'lost'),
    entry('assistant', 'text', 'done'), entry('user', 'text', 'thanks')], false, undefined, [])
  expect(turns).toHaveLength(3)
  expect(types(turns[1])).toEqual(['reasoning', 'tool-call', 'tool-call', 'data-activity', 'data-error', 'text'])
})

test('keeps the turns that did not change', () => {
  const messages = [entry('user', 'text', 'a'), entry('assistant', 'text', 'b'), entry('user', 'text', 'c'), entry('assistant', 'text', 'd')]
  const before = toTurns(messages, true, undefined, [])
  const after = toTurns([...messages.slice(0, 3), { ...messages[3], text: 'de' }], true, undefined, before)
  expect(after.map((turn, i) => turn === before[i])).toEqual([true, true, true, false])
})

test('asks once, for the latest request, when an agent reuses its id', () => {
  const ask = () => entry('permission', 'permission', 'rm x', '0')
  const turns = toTurns([ask(), entry('user', 'text', 'again'), ask(), ask()], true, '0', [])
  expect(turns.flatMap(parts).map(part => Boolean(part.approval))).toEqual([false, false, true])
})

test('shows a request from the history once when it is sent again, and keeps two that wait together', () => {
  const ask = (id?: string) => entry('permission', 'permission', 'rm x', id)
  expect(toTurns([ask(), ask('0')], true, '0', [])[0].entries).toHaveLength(1)
  expect(toTurns([ask('0'), ask('1')], true, '0', [])[0].entries).toHaveLength(2)
})

test('joins the chunks a long reply is stored in, and nothing else', () => {
  const joined = joinChunks([entry('user', 'text', 'a'), entry('user', 'text', 'b'), entry('assistant', 'thinking', 'hm'),
    entry('assistant', 'text', 'Go uses garbage collection'), entry('assistant', 'text', '.\n'), activity('tool'), activity('tool')])
  expect(joined.map(message => message.text).slice(0, 4)).toEqual(['a', 'b', 'hm', 'Go uses garbage collection.\n'])
  expect(joined).toHaveLength(6)
})
