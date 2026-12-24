import { Text } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { Dialog } from '../src/components/Dialog'
import { Option } from '../src/components/Option'
import { Segmented } from '../src/components/Segmented'

jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
jest.mock('../src/components/Screen', () => ({ useTopInset: () => 0, useBottomInset: () => 0 }))
jest.mock('../src/components/Modal', () => ({ Modal: 'Modal' }))
jest.mock('lucide-react-native', () => ({ Check: 'Check' }))

const render = (node: React.ReactElement) => {
  let tree: ReactTestRenderer
  act(() => { tree = create(node) })
  return tree!.root
}
const pressables = (root: ReactTestRenderer['root']) =>
  root.findAll((node) => typeof node.type !== 'string' && typeof node.props.onPress === 'function' && ('accessible' in node.props || 'accessibilityRole' in node.props), { deep: false })

test('a dialog closes on the backdrop, the back button and the escape gesture', () => {
  const close = jest.fn()
  const root = render(<Dialog title="Pick" onClose={close}><Text>Body</Text></Dialog>)
  act(() => pressables(root)[0].props.onPress())
  act(() => root.findByType('Modal' as never).props.onRequestClose())
  act(() => root.find((node) => typeof node.type === 'string' && Boolean(node.props.onAccessibilityEscape)).props.onAccessibilityEscape())
  expect(close).toHaveBeenCalledTimes(3)
})

test('an option says whether it is chosen, and an action is a button', () => {
  const row = (selected?: boolean) => pressables(render(<Option label="One" selected={selected} onPress={jest.fn()} />))[0].props
  expect(row(true)).toMatchObject({ accessibilityRole: 'radio', accessibilityState: { checked: true } })
  expect(row(false)).toMatchObject({ accessibilityRole: 'radio', accessibilityState: { checked: false } })
  expect(row().accessibilityRole).toBe('button')
})

test('a segmented control reports the option pressed', () => {
  const change = jest.fn()
  const root = render(<Segmented value="" onChange={change} items={[{ key: '', label: 'All' }, { key: 'a', label: 'A' }]} />)
  const [all, a] = pressables(root)
  expect(all.props.accessibilityState).toEqual({ checked: true })
  act(() => a.props.onPress())
  expect(change).toHaveBeenCalledWith('a')
})
