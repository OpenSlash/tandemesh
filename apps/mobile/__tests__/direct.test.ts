import { completionRequest, completionValues, directModes, directRuntimes, matchingHistory } from '../src/lib/direct'
import type { DirectTransport } from '../src/lib/api'

test('a detected native CLI does not need its ACP adapter', () => {
  const runtimes = directRuntimes({ id: 'a', name: 'a', status: 'online', runtimeDetails: [
    { id: 'codex', name: 'Codex', status: 'adapter-missing', directTransports: ['native'] },
    { id: 'other', name: 'Other', status: 'missing' },
    { id: 'gemini', name: 'Gemini', status: 'ready' },
  ] })
  expect(runtimes.map((item) => item.id)).toEqual(['codex', 'gemini'])
  const cliOnly = { id: 'b', name: 'b', status: 'online', runtimeDetails: [{ id: 'other', name: 'Other', status: 'missing', cli: '/bin/other' }] }
  expect(directRuntimes(cliOnly)).toEqual([])
  expect(directRuntimes(cliOnly, [{ id: 'other' }])).toHaveLength(1)
})

test('scope history even when an older server ignores the machine filter', () => {
  const entry = { machineId: 'a', agent: 'codex', cwd: '/App', id: '1', title: '', preview: '', updatedAt: '' }
  const items = [entry, { ...entry, machineId: 'b' }, { ...entry, machineId: undefined },
    { ...entry, cwd: '/app' }, { ...entry, agent: 'gemini' }]
  expect(matchingHistory(items, 'a', '/App/', 'codex')).toEqual([entry])
  const dsh = { ...entry, agent: 'dsh' }
  expect(matchingHistory([dsh], 'a', '/App', 'deepseek')).toEqual([dsh])
})

test('request completions from the live session, including full-width markers', () => {
  expect(completionRequest('／re', '1')).toEqual({ type: 'list-commands', payload: { query: 're', request_id: '1' } })
  expect(completionRequest('read ＠lib/a', '2')).toMatchObject({ type: 'list-dir', payload: { query: 'lib/a', request_id: '2' } })
  for (const marker of ['\\', '＼', '⁄', '∕']) {
    expect(completionRequest(`${marker}he`, '5')).toEqual({ type: 'list-commands', payload: { query: 'he', request_id: '5' } })
  }
  expect(completionRequest('docs/file', '3')).toBeNull()
  expect(completionRequest('/run now', '4')).toBeNull()
})

test('format actual runtime commands and session-relative files', () => {
  expect(completionValues('list-commands-response', { commands: [{ name: 'review' }, { name: '/review' }] })).toEqual(['/review'])
  expect(completionValues('list-dir-response', { entries: [{ display_path: 'lib/a', name: 'a' }] })).toEqual(['@lib/a'])
})

test('a terminal comes first where the CLI is installed, then the chats', () => {
  const runtime = { status: 'ready', directTransports: ['native', 'acp'] as DirectTransport[] }
  expect(directModes(runtime, true)).toEqual({ modes: ['terminal', 'native', 'acp'], mode: 'terminal' })
  expect(directModes(runtime, true, 'acp').mode).toEqual('acp')
  expect(directModes(runtime, false)).toEqual({ modes: ['native', 'acp'], mode: 'native' })
  expect(directModes({ status: 'missing' }, true)).toEqual({ modes: ['terminal'], mode: 'terminal' })
})

test('a refresh drops a choice that is gone, and an older plane picks the protocol itself', () => {
  expect(directModes({ status: 'ready', directTransports: ['native'] }, false, 'terminal').mode).toEqual('native')
  expect(directModes({ status: 'ready' }, true)).toEqual({ modes: [], mode: undefined })
})
