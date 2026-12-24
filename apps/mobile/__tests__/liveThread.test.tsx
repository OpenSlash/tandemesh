import { act, create, type ReactTestRenderer, type ReactTestRendererNode } from 'react-test-renderer'
import { LiveThread } from '../src/components/chat/LiveThread'
import type { LiveMessage } from '../src/lib/liveTurns'
import { buttons } from '../test/buttons'

jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: (key: string, params?: { count: number }) => (params ? `${key} ${params.count}` : key) }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }), tint: jest.fn() }))
jest.mock('../src/components/Markdown', () => ({ Markdown: ({ text }: { text: string }) => text }))
jest.mock('lucide-react-native', () => new Proxy({ __esModule: true }, { get: (target, key) => (key === '__esModule' ? true : 'Icon') }))

let n = 0
const entry = (role: LiveMessage['role'], kind: LiveMessage['kind'], text: string, requestId?: string): LiveMessage => ({ id: ++n, role, kind, text, requestId })
const step = (title: string, status = 'completed') => entry('assistant', 'activity', JSON.stringify({ id: title, revision: 1, source: 'codex', kind: 'tool', title, status }))

// The words on screen, in order.
const words = (node: ReactTestRendererNode | ReactTestRendererNode[] | null): string[] =>
  !node ? [] : typeof node === 'string' ? [node] : Array.isArray(node) ? node.flatMap(words) : words(node.children)

async function mount(messages: LiveMessage[], approval?: string) {
  const onApproval = jest.fn()
  let tree!: ReactTestRenderer
  await act(async () => { tree = create(<LiveThread messages={messages} busy empty="nothing" approval={approval} onApproval={onApproval} />) })
  const shown = () => words(tree.toJSON())
  const press = (label: string) => act(async () => { buttons(tree.root, label)[0].props.onPress() })
  return { tree, shown, press, onApproval }
}

test('shows each kind of entry and folds a long run of steps', async () => {
  const { tree, shown } = await mount([entry('user', 'text', 'Fix it'), entry('assistant', 'text', 'On it'), step('one'), step('two', 'failed'), step('three'), entry('system', 'error', 'Lost')])
  for (const text of ['Fix it', 'On it', 'live.steps 3', 'live.stepsFailed 1', 'three', 'Lost']) expect(shown()).toContain(text)
  expect(shown()).not.toContain('one')
  await act(async () => { tree.root.findAll(node => node.props.accessibilityState?.expanded === false && node.props.onPress)[0].props.onPress() })
  expect(shown()).toContain('one')
  await act(async () => tree.unmount())
})

test('answers a request once per press, and only offers it to who may answer', async () => {
  const ask = [entry('permission', 'permission', 'rm -rf build', 'r1')]
  const watching = await mount(ask)
  expect(watching.shown()).toContain('rm -rf build')
  expect(watching.shown()).not.toContain('live.approve')
  await act(async () => watching.tree.unmount())
  const holding = await mount(ask, 'r1')
  await holding.press('live.deny')
  expect(holding.onApproval.mock.calls).toEqual([[false]])
  await act(async () => holding.tree.unmount())
})
