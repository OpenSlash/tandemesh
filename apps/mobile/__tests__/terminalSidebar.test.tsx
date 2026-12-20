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
    async runtimeCatalog() { return { items: [] } }
    async terminals() { return { items: mockSessions } }
    async machines() { return { items: [] } }
  },
}))
jest.mock('../src/lib/errors', () => ({ userFacingError: () => 'error' }))
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: mockT }) }))
jest.mock('../src/lib/RouterContext', () => ({ useRouter: () => ({}) }))
jest.mock('../src/lib/SessionContext', () => ({ useSession: () => ({}) }))
jest.mock('../src/lib/WorkspaceContext', () => ({ useWorkspace: () => ({ workspace: { id: 'ws' } }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
jest.mock('../src/components/Screen', () => ({ useBottomInset: () => 0, useSideInsets: () => ({ right: 0 }) }))
jest.mock('../src/components/TerminalPanel', () => ({ TerminalPanel: 'TerminalPanel' }))
jest.mock('../src/components/TerminalRow', () => ({ TerminalRow: 'TerminalRow' }))
jest.mock('../src/components/Button', () => ({ Button: 'Button' }))

test('folding hides the list without replacing the shell; switching terminals always opens a viewer', async () => {
  let view!: ReactTestRenderer
  const panel = () => view.root.findByType(TerminalPanel)
  const rows = () => view.root.findAllByType(TerminalRow)
  await act(async () => { view = create(<TerminalScreen focused />) })
  act(() => rows()[0].props.onOpen())
  const original = panel()
  expect(rows()).toHaveLength(0)
  await act(async () => { panel().props.sidebar.toggle() })
  expect(rows()[0].props.selected).toBe(true)
  act(() => rows()[0].props.onOpen())
  for (const [width, height] of [[460, 665], [850, 380], [940, 665]]) {
    Object.assign(mockSize, { width, height })
    act(() => view.update(<TerminalScreen focused />))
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

jest.mock('../src/lib/preferences', () => ({
  loadPreference: async (key: string) => key.startsWith('terminal.recent.') ? 'two' : null,
  savePreference: async () => {},
}))

test('recent terminal requires an explicit tap and reattaches without control', async () => {
  let view!: ReactTestRenderer
  await act(async () => { view = create(<TerminalScreen focused />) })
  expect(view.root.findAllByType(TerminalPanel)).toHaveLength(0)
  const recent = view.root.find(node => node.props.label?.startsWith?.('flow.recent'))
  await act(async () => recent.props.onPress())
  const panel = view.root.findByType(TerminalPanel)
  expect(panel.props.initial.id).toBe('two')
  expect(panel.props.created).toBe(false)
  act(() => view.unmount())
})
