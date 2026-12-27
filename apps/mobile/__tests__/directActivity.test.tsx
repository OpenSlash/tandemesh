import { Text } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { ChatMessage } from '../src/components/chat/ChatMessage'
import { mergeActivity, readActivity } from '../src/lib/directActivity'

jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
jest.mock('../src/lib/theme', () => ({ tint: jest.fn(), useTheme: () => ({ colors: {} }) }))
jest.mock('../src/components/Markdown', () => ({ Markdown: 'Markdown' }))
jest.mock('lucide-react-native', () => ({ ChevronDown: 'ChevronDown', ChevronRight: 'ChevronRight', Check: 'Check', ShieldQuestion: 'ShieldQuestion', SquareTerminal: 'SquareTerminal', X: 'X' }))

const tool = { source: 'native', kind: 'tool', title: 'Read', status: 'started', id: 'a', revision: 1 }
const item = (value: unknown, id = 1) => ({ id, role: 'assistant' as const, kind: 'activity' as const, text: JSON.stringify(value) })

test('updates a tool in place and ignores replayed and invalid snapshots', () => {
  const first = item(tool)
  const second = item({ ...tool, id: 'b' }, 2)
  const done = item({ ...tool, status: 'returned', revision: 2 }, 3)
  const merged = mergeActivity([first, second], done)
  expect(merged).toEqual([{ ...done, id: 1 }, second])
  expect(mergeActivity(merged, first)).toBe(merged)
  expect(mergeActivity(merged, item({ ...tool, status: 'pass' }))).toBe(merged)
  expect(readActivity('{')).toBeNull()
})

test('plan starts collapsed and treats step content as plain text', () => {
  let tree!: ReactTestRenderer
  const plan = item({ kind: 'plan', source: 'acp', id: 'p', revision: 1, steps: [{ text: '**Check**', status: 'pending' }] })
  act(() => { tree = create(<ChatMessage item={plan} />) })
  const texts = () => tree.root.findAllByType(Text).flatMap(node => node.props.children)
  expect(texts()).not.toContain('**Check**')
  act(() => { tree.root.findByProps({ accessibilityRole: 'button' }).props.onPress() })
  expect(texts()).toContain('**Check**')
  act(() => tree.unmount())
})
