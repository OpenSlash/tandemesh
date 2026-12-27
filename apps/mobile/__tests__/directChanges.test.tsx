import { Text } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { DirectChanges } from '../src/components/DirectChanges'
import { TandemeshClient, type FolderChanges } from '../src/lib/api'
import { buttons } from '../test/buttons'

jest.mock('lucide-react-native', () => ({ ChevronLeft: 'ChevronLeft', RefreshCw: 'RefreshCw' }))
const mockTranslate = (key: string) => key
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: mockTranslate }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
jest.mock('../src/lib/SessionContext', () => ({ useSession: () => ({ host: 'https://plane.invalid' }) }))
jest.mock('../src/lib/tailnet', () => ({ routed: (url: string) => url }))
jest.mock('../src/components/Screen', () => ({ Screen: 'Screen' }))
jest.mock('../src/components/Modal', () => ({ Modal: 'Modal' }))
jest.mock('../src/components/ui/button', () => ({ Button: 'Button' }))

const file = 'src/a +#?.ts'
const changes: FolderChanges = {
  cwd: '/demo', repository: true, branch: 'dev',
  files: [{ path: file, status: 'MM' }, { path: 'notes', status: '??' }],
}
const detail = { ...changes, patch: { path: file, staged: '+first', unstaged: '-second', truncated: true } }
let view: ReactTestRenderer | undefined
const rows = () => view!.root.findAll(node => node.props.accessibilityRole === 'button' && typeof node.props.onPress === 'function')
const texts = () => view!.root.findAllByType(Text).map(node => node.props.children)

afterEach(() => {
  act(() => view?.unmount())
  view = undefined
  jest.restoreAllMocks()
})

test('encode the selected path without treating Git filename characters as URL delimiters', async () => {
  const fetch = jest.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(JSON.stringify(detail)))
  const client = new TandemeshClient('https://plane.invalid/', '')
  await client.directChanges('terminal-sessions', 't1', file)
  expect(fetch.mock.calls[0][0]).toBe('https://plane.invalid/api/v1/terminal-sessions/t1/changes?file=src%2Fa%20%2B%23%3F.ts')
})

// This first render also loads and transforms React Native's virtualized list on cold CI workers.
test('open tracked changes without fetching untracked contents and show both stages', async () => {
  const read = jest.spyOn(TandemeshClient.prototype, 'directChanges').mockResolvedValueOnce(changes).mockResolvedValueOnce(detail)
  await act(async () => { view = create(<DirectChanges source="conversations" id="c1" onClose={jest.fn()} />) })
  const [tracked, untracked] = rows()
  expect(untracked.props.disabled).toBe(true)
  expect(read).toHaveBeenCalledTimes(1)
  await act(async () => { tracked.props.onPress() })
  expect(read).toHaveBeenLastCalledWith('conversations', 'c1', file)
  expect(texts()).toEqual(expect.arrayContaining(['directGit.staged', '+first', 'directGit.unstaged', '-second', 'directGit.truncated']))
}, 20000)

test('returning to the file list discards a late patch response', async () => {
  let resolve!: (value: FolderChanges) => void
  const pending = new Promise<FolderChanges>(done => { resolve = done })
  jest.spyOn(TandemeshClient.prototype, 'directChanges').mockResolvedValueOnce(changes).mockReturnValueOnce(pending).mockResolvedValue(changes)
  await act(async () => { view = create(<DirectChanges source="terminal-sessions" id="t1" onClose={jest.fn()} />) })
  await act(async () => { rows()[0].props.onPress() })
  await act(async () => { buttons(view!.root, 'directGit.files')[0].props.onPress() })
  await act(async () => { resolve(detail) })
  expect(texts()).toContain('notes')
  expect(texts()).not.toContain('+first')
})
