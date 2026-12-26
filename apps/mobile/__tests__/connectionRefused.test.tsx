import { AppState, Text, type AppStateStatus } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { ConnectionGate } from '../src/components/ConnectionGate'
import { TandemeshApiError } from '../src/lib/api'
import { connect } from '../src/lib/connection'

jest.mock('../src/lib/connection', () => ({
  connect: jest.fn(),
  isUnauthorized: (error: { status?: number }) => error.status === 401,
}))
jest.mock('lucide-react-native', () => ({ ChevronRight: 'ChevronRight' }))
jest.mock('../src/components/ui/icon', () => ({ Icon: 'Icon' }))
jest.mock('../src/components/ui/dialog', () => ({}))
jest.mock('../src/lib/tailnet', () => ({ wakeTailnet: async () => undefined }))
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: (key: string) => key }), formatTime: () => '10:32' }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
jest.mock('../src/components/Screen', () => ({ Screen: 'Screen', BelowTop: 'BelowTop', useTopInset: () => 0 }))
jest.mock('../src/components/ui/button', () => ({ Button: 'Button' }))
jest.mock('../src/components/BrandLoader', () => ({ BrandLoader: 'BrandLoader' }))
jest.mock('../src/components/HostList', () => ({ HostList: 'HostList' }))

const session = { host: 'https://plane.invalid', token: 't', hosts: ['https://plane.invalid'] }
const answer = { host: session.host, workspaces: [{ id: 'w', name: 'Main' }] }
const refused = new TandemeshApiError('unauthorized', 401, '')

const buttons = (view: ReactTestRenderer) =>
  view.root.findAll((node) => (node.type as unknown) === 'Button').map((node) => node.props.children.props.children)

const gate = () => (
  <ConnectionGate session={session} onSessionChange={jest.fn()} onSignOut={jest.fn()}><Text>app</Text></ConnectionGate>
)

let change!: (state: AppStateStatus) => void
beforeEach(() => {
  jest.spyOn(AppState, 'addEventListener').mockImplementation((_name, callback) => {
    change = callback as typeof change
    return { remove: jest.fn() }
  })
})

test('one refusal while reconnecting does not end the pairing', async () => {
  jest.useFakeTimers()
  jest.mocked(connect).mockResolvedValueOnce(answer).mockRejectedValueOnce(refused).mockResolvedValue(answer)
  let view!: ReactTestRenderer
  await act(async () => { view = create(gate()) })
  act(() => change('background'))
  await act(async () => change('active'))
  expect(buttons(view)).toEqual([])
  await act(async () => { await jest.advanceTimersByTimeAsync(6000) })
  expect(JSON.stringify(view.toJSON())).not.toContain('connect.')
  act(() => view.unmount())
  jest.useRealTimers()
})

test('a refused pairing can be tried again', async () => {
  jest.mocked(connect).mockReset().mockRejectedValue(refused)
  let view!: ReactTestRenderer
  await act(async () => { view = create(gate()) })
  expect(buttons(view)).toEqual(['common.retry', 'connect.repair'])
  act(() => view.unmount())
})
