import { completionRequest, completionValues, directRuntimes, directSelection, matchingHistory } from '../src/lib/direct'

test('a detected native CLI does not need its ACP adapter', () => {
  const runtimes = directRuntimes({ id: 'a', name: 'a', status: 'online', runtimeDetails: [
    { id: 'codex', name: 'Codex', status: 'adapter-missing', directTransports: ['native'] },
    { id: 'other', name: 'Other', status: 'missing' },
    { id: 'gemini', name: 'Gemini', status: 'ready' },
  ] })
  expect(runtimes.map((item) => item.id)).toEqual(['codex', 'gemini'])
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

test('Auto pins the displayed protocol and preserves a valid override', () => {
  expect(directSelection(['native', 'acp'], 'auto')).toEqual({ mode: 'auto', resolved: 'native' })
  expect(directSelection(['native', 'acp'], 'acp')).toEqual({ mode: 'acp', resolved: 'acp' })
})

test('a refresh removes unavailable overrides and leaves legacy machines unpinned', () => {
  expect(directSelection(['native'], 'acp')).toEqual({ mode: 'auto', resolved: 'native' })
  expect(directSelection([], 'native')).toEqual({ mode: 'auto', resolved: undefined })
})
