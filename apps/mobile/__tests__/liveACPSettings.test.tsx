import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { LiveSessionPanel } from '../src/components/LiveSessionPanel'
import type { Conversation } from '../src/lib/api'
import { PageHeader, type PageHeaderState } from '../src/lib/PageHeader'
import { buttons } from '../test/buttons'

jest.mock('react-native-webview', () => ({ WebView: 'WebView' }))
jest.mock('../src/lib/api', () => ({
  TandemeshClient: class {
    async conversation() { return { messages: [] } }
    async conversationTranscript() { return { items: [] } }
    async conversationRuntime() { return { owner: { kind: '' } } }
    async resumeConversation() { return { hostId: 'demo' } }
  },
}))
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }), tint: jest.fn() }))
jest.mock('../src/lib/SessionContext', () => ({ useSession: () => ({ host: 'https://plane.invalid', token: '' }) }))
jest.mock('../src/lib/tailnet', () => ({ routed: (url: string) => url }))
jest.mock('../src/lib/KeepAwake', () => ({ useAwakeRequest: jest.fn(), useAwakeSettings: () => ({}) }))
jest.mock('../src/lib/useAgentName', () => ({ useAgentName: () => jest.fn() }))
jest.mock('../src/lib/preferences', () => ({ removePreference: jest.fn() }))
jest.mock('../src/components/Screen', () => ({ useTopInset: () => 0, useBottomInset: () => 0 }))
jest.mock('../src/components/Modal', () => ({ Modal: 'Modal' }))
jest.mock('../src/components/ui/button', () => ({ Button: 'Button' }))
jest.mock('../src/components/HostIcons', () => ({ StatusDot: 'StatusDot' }))
jest.mock('../src/components/chat/LiveThread', () => ({ LiveThread: 'LiveThread' }))
jest.mock('../src/components/chat/ChatComposer', () => ({ ChatComposer: ({ toolbar }: { toolbar: React.ReactNode }) => toolbar, ComposerChip: 'Chip' }))
jest.mock('lucide-react-native', () => new Proxy({ __esModule: true }, { get: (target, key) => (key === '__esModule' ? true : 'Icon') }))

test('applies only agent-confirmed values and closes the picker on control loss', () => {
  jest.useFakeTimers()
  const previous = globalThis.WebSocket
  let tree: ReactTestRenderer | undefined
  let ws!: Socket
  class Socket {
    static OPEN = 1
    readyState = 1
    send = jest.fn()
    close = jest.fn()
    onopen!: () => void
    onmessage!: (event: { data: string }) => void
    constructor() { ws = this }
  }
  globalThis.WebSocket = Socket as unknown as typeof WebSocket
  const emit = (payload: unknown, type = 'keepalive') => act(() => ws.onmessage({ data: JSON.stringify({ type, payload }) }))
  const chip = () => tree!.root.findByProps({ accessibilityLabel: 'Mode' })
  const options = () => tree!.root.findAll(node => node.props.accessibilityRole === 'radio' && typeof node.props.onPress === 'function')
  const mode = { kind: 'select', id: 'style', current: 'ask', name: 'Mode', options: [{ id: 'ask' }, { id: 'plan' }] }
  try {
    act(() => { tree = create(<LiveSessionPanel hostId="demo" />) })
    act(() => { jest.advanceTimersByTime(200) })
    act(() => ws.onopen())
    emit({ action: 'lease', controller: true }, 'control')
    emit({ acp_settings: [mode] })
    act(() => chip().props.onPress())
    // An accessible dialog groups the entire sheet into a single VoiceOver target.
    const dialog = tree!.root.findAll(node => typeof node.props.onAccessibilityEscape === 'function')
      .find(node => node.findAllByProps({ accessibilityRole: 'radio' }).length > 0)
    expect(dialog?.props.accessible).toBe(false)
    expect(options().map(option => option.props.accessibilityState.checked)).toEqual([true, false])
    act(() => dialog!.props.onAccessibilityEscape())
    expect(options()).toHaveLength(0)
    expect(ws.send).not.toHaveBeenCalled()
    act(() => chip().props.onPress())
    act(() => options()[1].props.onPress())
    expect(JSON.parse(ws.send.mock.calls[0][0])).toEqual({ type: 'session-config', payload: { acp_setting: { kind: 'select', id: 'style', value: 'plan' } } })
    expect(chip().props.label).toBe('ask')
    emit({ acp_settings: [{ ...mode, current: 'plan' }] })
    expect(chip().props.label).toBe('plan')
    act(() => chip().props.onPress())
    expect(options()).toHaveLength(2)
    emit({ action: 'lease', controller: false }, 'control')
    expect(options()).toHaveLength(0)
    act(() => chip().props.onPress())
    expect(options()).toHaveLength(0)
    emit({ acp_settings: [] })
    expect(tree!.root.findAllByProps({ accessibilityLabel: 'Mode' })).toHaveLength(0)
  } finally {
    act(() => tree?.unmount())
    globalThis.WebSocket = previous
    jest.useRealTimers()
  }
}, 20000)

test.each(['close', 'heartbeat timeout'])('drops live controls on %s and can reattach to the same host', async reason => {
  jest.useFakeTimers()
  const previous = globalThis.WebSocket
  let tree: ReactTestRenderer | undefined
  const sockets: Socket[] = []
  class Socket {
    static OPEN = 1
    readyState = 1
    send = jest.fn()
    close = jest.fn()
    onopen!: () => void
    onclose!: () => void
    onmessage!: (event: { data: string }) => void
    constructor() { sockets.push(this) }
    emit(type: string, payload: unknown) { this.onmessage({ data: JSON.stringify({ type, payload }) }) }
  }
  globalThis.WebSocket = Socket as unknown as typeof WebSocket
  const controls = () => buttons(tree!.root, 'work.take')
  const models = () => tree!.root.findAllByProps({ accessibilityLabel: 'live.model' })
  try {
    await act(async () => { tree = create(<LiveSessionPanel hostId="demo" conversationId="c" />) })
    act(() => { jest.advanceTimersByTime(200) })
    const first = sockets[0]
    act(() => {
      first.onopen()
      first.emit('control', { action: 'lease', controller: false })
      first.emit('keepalive', { model: 'old' })
      first.emit('control', { action: 'heartbeat' })
    })
    expect(controls()).toHaveLength(1)
    expect(models()).toHaveLength(1)
    await act(async () => {
      if (reason === 'close') first.onclose()
      else jest.advanceTimersByTime(20000)
    })
    expect(controls()).toHaveLength(0)
    expect(models()).toHaveLength(0)
    expect(sockets).toHaveLength(1)
    await act(async () => { buttons(tree!.root, 'live.reconnect')[0].props.onPress() })
    act(() => { jest.advanceTimersByTime(200) })
    expect(sockets).toHaveLength(2)
    act(() => {
      sockets[1].onopen()
      first.emit('keepalive', { model: 'stale' })
      first.onclose()
    })
    expect(controls()).toHaveLength(0)
    expect(models()).toHaveLength(0)
    act(() => sockets[1].emit('control', { action: 'lease', controller: false }))
    expect(controls()).toHaveLength(1)
    expect(sockets[1].send).not.toHaveBeenCalled()
  } finally {
    act(() => tree?.unmount())
    globalThis.WebSocket = previous
    jest.useRealTimers()
  }
}, 20000)

test('the page header names the conversation, and its menu leads with preview and changes', () => {
  jest.useFakeTimers()
  const previous = globalThis.WebSocket
  globalThis.WebSocket = class { static OPEN = 1; readyState = 1; send = jest.fn(); close = jest.fn() } as unknown as typeof WebSocket
  let header: PageHeaderState | null = null
  const onOpenSessions = jest.fn()
  const conversation = { id: 'c', title: 'Fix login', runtimeId: 'codex', cwd: '/work/shop' } as Conversation
  let tree: ReactTestRenderer | undefined
  try {
    act(() => {
      tree = create(
        <PageHeader.Provider value={(next) => { header = next }}>
          <LiveSessionPanel hostId="demo" conversationId="c" conversation={conversation} onOpenSessions={onOpenSessions} />
        </PageHeader.Provider>,
      )
    })
    expect(header!.title).toBe('Fix login')
    expect(header!.status).toEqual({ tone: 'off', text: 'live.statusOffline · codex · shop' })
    expect(header!.menu.map((item) => item.key)).toEqual(['preview', 'changes', 'switch', 'details'])
    act(() => header!.onPick('switch'))
    expect(onOpenSessions).toHaveBeenCalledTimes(1)
    // Where the header cannot hold a menu, the page opens its own.
    const entry = () => tree!.root.findAllByProps({ accessibilityLabel: 'preview.title', accessibilityRole: 'button' })
    expect(entry()).toHaveLength(0)
    act(() => header!.onMenu())
    expect(entry().length).toBeGreaterThan(0)
  } finally {
    act(() => tree?.unmount())
    globalThis.WebSocket = previous
    jest.useRealTimers()
  }
  expect(header).toBeNull()
})
