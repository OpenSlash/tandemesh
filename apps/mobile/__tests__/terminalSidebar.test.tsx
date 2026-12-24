import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { TerminalPanel } from '../src/components/TerminalPanel'
import { TerminalRow } from '../src/components/TerminalRow'
import { TerminalScreen } from '../src/screens/TerminalScreen'

const mockSize = { width: 940, height: 665 }
const mockT = (key: string) => key
const mockSessions = [{ id: 'one', machineId: 'm' }, { id: 'two', machineId: 'm' }]
jest.mock('react-native/Libraries/Utilities/useWindowDimensions', () => ({ default: () => mockSize }))
jest.mock('../src/lib/api', () => ({
  TandemeshClient: class {
    async terminal(id: string) { return mockSessions.find((session) => session.id === id) }
    async terminals() { return { items: mockSessions } }
    async machines() { return { items: [] } }
  },
}))
jest.mock('../src/lib/errors', () => ({ userFacingError: () => 'error' }))
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: mockT }) }))
const mockParams: Record<string, string> = { id: 'one' }
jest.mock('../src/lib/RouterContext', () => ({ useRouter: () => ({ params: mockParams, back: () => {} }) }))
jest.mock('../src/lib/SessionContext', () => ({ useSession: () => ({}) }))
jest.mock('../src/lib/WorkspaceContext', () => ({ useWorkspace: () => ({ workspace: { id: 'ws' } }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
jest.mock('../src/components/Screen', () => ({ useBottomInset: () => 0, useSideInsets: () => ({ right: 0 }) }))
jest.mock('../src/components/TerminalPanel', () => ({ TerminalPanel: 'TerminalPanel' }))
jest.mock('../src/components/TerminalRow', () => ({ TerminalRow: 'TerminalRow' }))
jest.mock('../src/components/ui/button', () => ({ Button: 'Button' }))

jest.mock('../src/lib/preferences', () => ({
  loadPreference: async () => null,
  savePreference: async () => {},
}))

test('folding hides the list without replacing the shell; switching terminals always opens a viewer', async () => {
  let view!: ReactTestRenderer
  const panel = () => view.root.findByType(TerminalPanel)
  const rows = () => view.root.findAllByType(TerminalRow)
  await act(async () => { view = create(<TerminalScreen focused />) })
  const original = panel()
  expect(original.props.initial.id).toBe('one')
  expect(original.props.created).toBe(false)
  expect(rows()).toHaveLength(0)
  await act(async () => { panel().props.sidebar.toggle() })
  expect(rows()[0].props.selected).toBe(true)
  act(() => rows()[0].props.onOpen())
  for (const [width, height] of [[460, 665], [850, 380], [940, 665]]) {
    Object.assign(mockSize, { width, height })
    await act(async () => view.update(<TerminalScreen focused />))
    expect(panel()).toBe(original)
    expect(rows()).toHaveLength(width === 940 ? 2 : 0)
  }
  act(() => rows()[1].props.onOpen())
  expect(panel()).not.toBe(original)
  expect(panel().props.initial.id).toBe('two')
  expect(panel().props.created).toBe(false)
  act(() => panel().props.sidebar.toggle())
  expect(rows()).toHaveLength(0)
  act(() => view.unmount())
})

test('a terminal Direct has just started takes the keyboard', async () => {
  Object.assign(mockParams, { id: 'two', created: '1' })
  let view!: ReactTestRenderer
  await act(async () => { view = create(<TerminalScreen focused />) })
  const panel = view.root.findByType(TerminalPanel)
  expect(panel.props.initial.id).toBe('two')
  expect(panel.props.created).toBe(true)
  act(() => view.unmount())
})
