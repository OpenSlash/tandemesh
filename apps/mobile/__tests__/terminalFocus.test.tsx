import { AppState, type AppStateStatus } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { WebView } from 'react-native-webview'
import { TerminalPanel } from '../src/components/TerminalPanel'

jest.mock('react-native-webview', () => ({ WebView: 'WebView' }))
jest.mock('../src/components/Button', () => ({ Button: 'Button' }))
jest.mock('../src/components/TerminalText', () => ({ TerminalText: 'TerminalText' }))
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
jest.mock('../src/lib/SessionContext', () => ({ useSession: () => ({ host: 'https://plane.invalid' }) }))
jest.mock('../src/lib/tailnet', () => ({ routed: (url: string) => url }))

const initial = { id: 't', machineId: 'm', workspaceId: 'w', shell: 'sh', status: 'running', cols: 80, rows: 24 }
const panel = (focused: boolean) => <TerminalPanel initial={initial} focused={focused} created onClose={jest.fn()} onReopen={jest.fn()} />
const sockets: TestSocket[] = []
class TestSocket {
  static OPEN = 1
  readyState = TestSocket.OPEN
  send = jest.fn()
  close = jest.fn()
  onmessage?: (event: { data: string }) => void
  constructor(readonly url: string) { sockets.push(this) }
  receive(frame: object) { this.onmessage?.({ data: JSON.stringify(frame) }) }
}

const originalSocket = globalThis.WebSocket
const originalState = AppState.currentState
let view: ReactTestRenderer
let change: (state: AppStateStatus) => void
const page = (frame: object) => view.root.findByType(WebView).props.onMessage({ nativeEvent: { data: JSON.stringify(frame) } })

beforeEach(() => {
  globalThis.WebSocket = TestSocket as unknown as typeof WebSocket
  AppState.currentState = 'active'
  jest.spyOn(AppState, 'addEventListener').mockImplementation((_name, listener) => {
    change = listener as typeof change
    return { remove: jest.fn() }
  })
})
afterEach(() => {
  act(() => view.unmount())
  globalThis.WebSocket = originalSocket
  AppState.currentState = originalState
  sockets.length = 0
  jest.restoreAllMocks()
})

test('creation finishing in the background waits for foreground and starts as a viewer', () => {
  AppState.currentState = 'background'
  act(() => { view = create(panel(true)) })
  act(() => page({ type: 'ready' }))
  expect(sockets).toHaveLength(0)
  act(() => change('active'))
  expect(sockets[0].url).toContain('mode=watch&after=0')
})

test('leaving before the WebView is ready cancels automatic control', () => {
  act(() => { view = create(panel(true)) })
  act(() => view.update(panel(false)))
  act(() => page({ type: 'ready' }))
  expect(sockets).toHaveLength(0)
  act(() => view.update(panel(true)))
  expect(sockets[0].url).toContain('mode=watch&after=0')
})

test('resume replays the last visible position and ignores late frames from the old socket', () => {
  act(() => { view = create(panel(true)) })
  act(() => page({ type: 'ready' }))
  const first = sockets[0]
  expect(first.url).toContain('mode=auto&after=0')
  act(() => {
    first.receive({ type: 'control', lease: 7 })
    first.receive({ type: 'output', seq: 12, data: 'ok' })
  })
  act(() => change('background'))
  expect(first.close).toHaveBeenCalledTimes(1)
  act(() => change('active'))
  expect(sockets[1].url).toContain('mode=watch&after=12')
  act(() => {
    first.receive({ type: 'control', lease: 7 })
    first.receive({ type: 'output', seq: 13, data: 'late' })
    page({ type: 'input', lease: 7, data: 'x' })
  })
  expect(sockets[1].send).not.toHaveBeenCalled()
  act(() => view.update(panel(false)))
  act(() => view.update(panel(true)))
  expect(sockets[2].url).toContain('mode=watch&after=12')
})
