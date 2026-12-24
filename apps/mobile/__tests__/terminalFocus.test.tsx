import { AppState, Keyboard, Platform, type AppStateStatus } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { WebView } from 'react-native-webview'
import { showTerminalKeyboard } from '../src/lib/device'
import { KeyboardSpace } from '../src/components/KeyboardSpace'
import { TerminalPanel } from '../src/components/TerminalPanel'
import { buttons } from '../test/buttons'

jest.mock('../src/lib/device', () => ({ showTerminalKeyboard: jest.fn() }))
jest.mock('react-native-webview', () => ({ WebView: 'WebView' }))
jest.mock('../src/components/ui/button', () => ({ Button: 'Button' }))
// Icons render as plain elements named after themselves.
jest.mock('lucide-react-native', () => new Proxy({}, { get: (_target, name) => name }))
jest.mock('../src/components/HostIcons', () => ({ StatusDot: 'StatusDot' }))
jest.mock('../src/components/TerminalText', () => ({ TerminalText: 'TerminalText' }))
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
const mockSession = { host: 'https://plane.invalid', routePending: false }
jest.mock('../src/lib/SessionContext', () => ({ useSession: () => mockSession }))
jest.mock('../src/lib/tailnet', () => ({ routed: (url: string) => url }))

const initial = { id: 't', machineId: 'm', workspaceId: 'w', shell: 'sh', status: 'running', cols: 80, rows: 24 }
const panel = (focused: boolean) => <TerminalPanel initial={initial} focused={focused} created onClose={jest.fn()} onReopen={jest.fn()} />
const sockets: TestSocket[] = []
class TestSocket {
  static OPEN = 1
  readyState = TestSocket.OPEN
  send = jest.fn()
  close = jest.fn()
  onclose?: () => void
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
  mockSession.host = 'https://plane.invalid'
  mockSession.routePending = false
  jest.useRealTimers()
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

test('renderer startup timeout only counts foreground time and retry opens a fresh viewer', () => {
  jest.useFakeTimers()
  act(() => { view = create(panel(true)) })
  act(() => change('background'))
  act(() => jest.advanceTimersByTime(15000))
  expect(view.root.findAllByType(WebView)).toHaveLength(1)
  act(() => change('active'))
  act(() => jest.advanceTimersByTime(10000))
  expect(view.root.findAllByType(WebView)).toHaveLength(0)
  expect(sockets).toHaveLength(0)
  act(() => buttons(view.root, 'common.retry')[0].props.onPress())
  act(() => page({ type: 'ready' }))
  expect(sockets[0].url).toContain('mode=watch&after=0')
})

test('a renderer crash closes the old socket and retries with a full replay', () => {
  act(() => { view = create(panel(true)) })
  act(() => page({ type: 'ready' }))
  act(() => sockets[0].receive({ type: 'output', seq: 8, data: 'old' }))
  act(() => view.root.findByType(WebView).props.onRenderProcessGone())
  expect(sockets[0].close).toHaveBeenCalledTimes(1)
  act(() => buttons(view.root, 'common.retry')[0].props.onPress())
  act(() => page({ type: 'ready' }))
  expect(sockets[1].url).toContain('mode=watch&after=0')
})

test('foreground waits for the new route, then resumes the same page in watch mode', () => {
  act(() => { view = create(panel(true)) })
  act(() => page({ type: 'ready' }))
  const web = view.root.findByType(WebView)
  act(() => sockets[0].receive({ type: 'output', seq: 12, data: 'ok' }))
  act(() => change('background'))
  mockSession.routePending = true
  act(() => change('active'))
  expect(sockets).toHaveLength(1)
  mockSession.host = 'https://alternate.invalid'
  mockSession.routePending = false
  act(() => view.update(panel(true)))
  expect(view.root.findByType(WebView)).toBe(web)
  expect(sockets[1].url).toBe('wss://alternate.invalid/api/v1/terminal-sessions/t/ws?mode=watch&after=12')
})

test('a stalled handshake retries once even without a native close event', () => {
  jest.useFakeTimers()
  act(() => { view = create(panel(true)) })
  act(() => page({ type: 'ready' }))
  act(() => jest.advanceTimersByTime(10750))
  expect(sockets[0].close).toHaveBeenCalledTimes(1)
  expect(sockets[1].url).toContain('mode=watch&after=0')
  act(() => {
    sockets[0].onclose?.()
    sockets[1].receive({ type: 'control', lease: 0 })
    jest.advanceTimersByTime(20000)
  })
  expect(sockets).toHaveLength(2)
})

test('the first iOS keyboard press requests native focus before DOM focus', () => {
  expect(Platform.OS).toBe('ios')
  const calls: string[] = []
  const web = { requestFocus: () => calls.push('native'), injectJavaScript: (js: string) => calls.push(js) }
  act(() => { view = create(panel(true), { createNodeMock: () => web }) })
  act(() => page({ type: 'ready' }))
  act(() => sockets[0].receive({ type: 'control', lease: 3 }))
  calls.length = 0
  act(() => view.root.findByProps({ label: 'terminal.keyboard' }).props.onPress())
  expect(calls).toEqual(['native', expect.stringContaining('"type":"focus"')])
  expect(sockets[0].send).not.toHaveBeenCalled()
})

test('Enter cannot use a stale grant', () => {
  act(() => { view = create(panel(true)) })
  act(() => page({ type: 'ready' }))
  act(() => sockets[0].receive({ type: 'control', lease: 3 }))
  const enter = view.root.findByProps({ label: 'Enter' }).props.onPress
  act(() => enter())
  expect(sockets[0].send).toHaveBeenCalledWith(JSON.stringify({ type: 'input', lease: 3, data: '\r' }))
  act(() => sockets[0].receive({ type: 'control', lease: 0 }))
  act(() => enter())
  expect(sockets[0].send).toHaveBeenCalledTimes(1)
  expect(view.root.findAllByProps({ label: 'Enter' })).toHaveLength(0)
})

test('Android only opens the IME after the current controller gets DOM focus', () => {
  const old = Object.getOwnPropertyDescriptor(Platform, 'OS')!
  Object.defineProperty(Platform, 'OS', { configurable: true, value: 'android' })
  try {
    const web = { requestFocus: jest.fn(), injectJavaScript: jest.fn() }
    act(() => { view = create(panel(true), { createNodeMock: () => web }) })
    act(() => page({ type: 'ready' }))
    act(() => sockets[0].receive({ type: 'control', lease: 7 }))
    act(() => view.root.findByProps({ label: 'terminal.keyboard' }).props.onPress())
    expect(web.requestFocus).toHaveBeenCalledTimes(1)
    expect(web.injectJavaScript).toHaveBeenLastCalledWith(expect.stringContaining('"notify":true'))
    act(() => page({ type: 'focused', lease: 6 }))
    expect(showTerminalKeyboard).not.toHaveBeenCalled()
    act(() => page({ type: 'focused', lease: 7 }))
    act(() => sockets[0].receive({ type: 'control', lease: 0 }))
    act(() => page({ type: 'focused', lease: 7 }))
    expect(showTerminalKeyboard).toHaveBeenCalledTimes(1)
    expect(sockets[0].send).not.toHaveBeenCalled()
  } finally {
    Object.defineProperty(Platform, 'OS', old)
  }
})

test('HarmonyOS keeps the key strip in the padded panel and renews focus after keyboard dismissal', () => {
  const old = Object.getOwnPropertyDescriptor(Platform, 'OS')!
  Object.defineProperty(Platform, 'OS', { configurable: true, value: 'harmony' })
  try {
    const visible = jest.spyOn(Keyboard, 'isVisible').mockReturnValue(false)
    const calls: string[] = []
    const web = { requestFocus: () => calls.push('native'), injectJavaScript: (js: string) => calls.push(js) }
    act(() => { view = create(panel(true), { createNodeMock: () => web }) })
    act(() => page({ type: 'ready' }))
    act(() => sockets[0].receive({ type: 'control', lease: 3 }))
    const container = view.root.findByType(KeyboardSpace)
    expect(container.props.webInput).toBe(true)
    expect(container.findByProps({ label: 'Enter' })).toBeDefined()
    const press = container.findByProps({ label: 'terminal.keyboard' }).props.onPress
    calls.length = 0
    act(() => press())
    expect(calls).toEqual([expect.stringContaining('"type":"blur"'), 'native', expect.stringContaining('"type":"focus","lease":3')])
    expect(calls[2]).toContain('"notify":true')
    jest.mocked(showTerminalKeyboard).mockClear()
    act(() => page({ type: 'focused', lease: 3 }))
    expect(showTerminalKeyboard).toHaveBeenCalledTimes(1)
    visible.mockReturnValue(true)
    calls.length = 0
    act(() => press())
    expect(calls).toEqual(['native', expect.stringContaining('"type":"focus"')])
    act(() => sockets[0].receive({ type: 'control', lease: 0 }))
    calls.length = 0
    act(() => press())
    expect(calls).toEqual([])
    act(() => page({ type: 'focused', lease: 3 }))
    expect(showTerminalKeyboard).toHaveBeenCalledTimes(1)
    expect(sockets[0].send).not.toHaveBeenCalled()
  } finally {
    Object.defineProperty(Platform, 'OS', old)
  }
})

test('a short Android panel tightens the key strip without replacing the terminal', () => {
  const old = Object.getOwnPropertyDescriptor(Platform, 'OS')!
  Object.defineProperty(Platform, 'OS', { configurable: true, value: 'android' })
  try {
    const injectJavaScript = jest.fn()
    act(() => { view = create(panel(true), { createNodeMock: () => ({ injectJavaScript }) }) })
    act(() => page({ type: 'ready' }))
    act(() => sockets[0].receive({ type: 'control', lease: 7 }))
    const web = view.root.findByType(WebView)
    const resize = (height: number) => act(() => {
      view.root.findByType(KeyboardSpace).props.onLayout({ nativeEvent: { layout: { height } } })
    })
    resize(270)
    resize(104)
    expect(injectJavaScript).toHaveBeenLastCalledWith(expect.stringContaining('"compact","enabled":true'))
    expect(view.root.findByProps({ label: 'terminal.release' })).toBeDefined()
    expect(view.root.findByProps({ label: 'Esc' })).toBeDefined()
    act(() => view.root.findByProps({ label: 'Enter' }).props.onPress())
    expect(sockets[0].send).toHaveBeenCalledWith(JSON.stringify({ type: 'input', lease: 7, data: '\r' }))
    expect(view.root.findByType(WebView)).toBe(web)
    resize(270)
    expect(injectJavaScript).toHaveBeenLastCalledWith(expect.stringContaining('"compact","enabled":false'))
    expect(view.root.findByType(WebView)).toBe(web)
    expect(sockets).toHaveLength(1)
    resize(104)
    act(() => sockets[0].receive({ type: 'control', lease: 0 }))
    expect(view.root.findByProps({ label: 'terminal.take' })).toBeDefined()
    expect(view.root.findAllByProps({ label: 'Enter' })).toHaveLength(0)
  } finally {
    Object.defineProperty(Platform, 'OS', old)
  }
})

test('a latched Ctrl changes the next typed character only', () => {
  act(() => { view = create(panel(true)) })
  act(() => page({ type: 'ready' }))
  act(() => sockets[0].receive({ type: 'control', lease: 4 }))
  act(() => view.root.findByProps({ label: 'Ctrl' }).props.onPress())
  act(() => page({ type: 'input', lease: 4, data: 'c' }))
  act(() => page({ type: 'input', lease: 4, data: 'c' }))
  expect(sockets[0].send.mock.calls.map(([frame]) => JSON.parse(frame).data)).toEqual(['\x03', 'c'])
})

test('less frequent actions open from the command button', () => {
  const injectJavaScript = jest.fn()
  act(() => { view = create(panel(true), { createNodeMock: () => ({ injectJavaScript }) }) })
  act(() => page({ type: 'ready' }))
  act(() => sockets[0].receive({ type: 'control', lease: 2 }))
  expect(view.root.findAllByProps({ accessibilityLabel: 'terminal.zoomIn' })).toHaveLength(0)
  act(() => view.root.findByProps({ label: 'terminal.more' }).props.onPress())
  const zoom = view.root.findByProps({ accessibilityLabel: 'terminal.zoomIn', accessibilityRole: 'button' })
  act(() => zoom.props.onPress())
  expect(injectJavaScript).toHaveBeenLastCalledWith(expect.stringContaining('"zoom","delta":1'))
  // Text size changes step by step, so the menu stays open; other choices close it.
  act(() => view.root.findByProps({ accessibilityLabel: 'terminal.copy', accessibilityRole: 'button' }).props.onPress())
  expect(injectJavaScript).toHaveBeenLastCalledWith(expect.stringContaining('"type":"copy"'))
  expect(view.root.findAllByProps({ accessibilityLabel: 'terminal.zoomIn' })).toHaveLength(0)
})
