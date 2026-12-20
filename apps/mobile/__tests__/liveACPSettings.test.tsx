import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { LiveSessionPanel } from '../src/components/LiveSessionPanel'

jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }), tint: jest.fn() }))
jest.mock('../src/lib/SessionContext', () => ({ useSession: () => ({ host: 'https://plane.invalid', token: '' }) }))
jest.mock('../src/lib/tailnet', () => ({ routed: (url: string) => url }))
jest.mock('../src/lib/KeepAwake', () => ({ useAwakeRequest: jest.fn(), useAwakeSettings: () => ({}) }))
jest.mock('../src/lib/useAgentName', () => ({ useAgentName: () => jest.fn() }))
jest.mock('../src/lib/preferences', () => ({ removePreference: jest.fn() }))
jest.mock('../src/components/Screen', () => ({ useTopInset: () => 0 }))
jest.mock('../src/components/Modal', () => ({ Modal: 'Modal' }))
jest.mock('../src/components/Button', () => ({ Button: 'Button' }))
jest.mock('../src/components/HostIcons', () => ({ StatusDot: 'StatusDot' }))
jest.mock('../src/components/chat/ChatMessage', () => ({ ChatMessage: 'ChatMessage' }))
jest.mock('../src/components/chat/ChatComposer', () => ({ ChatComposer: ({ toolbar }: { toolbar: React.ReactNode }) => toolbar, ComposerChip: 'Chip' }))
jest.mock('lucide-react-native', () => ({ Check: 'Check', Info: 'Info', X: 'X' }))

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
    act(() => { tree = create(<LiveSessionPanel visible hostId="demo" onClose={jest.fn()} />) })
    act(() => { jest.advanceTimersByTime(200) })
    act(() => ws.onopen())
    emit({ acp_settings: [mode] })
    act(() => chip().props.onPress())
    // An accessible backdrop groups the entire sheet into a single VoiceOver target.
    const backdrop = tree!.root.findAll(node => typeof node.props.onAccessibilityEscape === 'function')
      .find(node => node.findAllByProps({ accessibilityRole: 'radio' }).length > 0)
    expect(backdrop?.props.accessible).toBe(false)
    expect(options().map(option => option.props.accessibilityState.checked)).toEqual([true, false])
    act(() => backdrop!.props.onAccessibilityEscape())
    expect(options()).toHaveLength(0)
    expect(ws.send).not.toHaveBeenCalled()
    act(() => chip().props.onPress())
    act(() => options()[1].props.onPress())
    expect(JSON.parse(ws.send.mock.calls[0][0])).toEqual({ type: 'session-config', payload: { acp_setting: { kind: 'select', id: 'style', value: 'plan' } } })
    expect(chip().props.label).toBe('Mode · ask')
    emit({ acp_settings: [{ ...mode, current: 'plan' }] })
    expect(chip().props.label).toBe('Mode · plan')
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
