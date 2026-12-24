import { Modal as NativeModal, View } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { Modal } from '../src/components/Modal'
import { Picker } from '../src/components/ui/select'

jest.mock('../src/components/Screen', () => ({ useTopInset: () => 0, useBottomInset: () => 0 }))
jest.mock('lucide-react-native', () => ({ Check: 'Check', ChevronDown: 'ChevronDown' }))

const host = (root: ReactTestRenderer['root'], role: string) =>
  root.findAll((node) => typeof node.type === 'string' && node.props.role === role)

function open() {
  const change = jest.fn()
  const close = jest.fn()
  let tree: ReactTestRenderer
  act(() => {
    tree = create(
      <Modal visible transparent onRequestClose={close}>
        <View><Picker value="a" options={[{ value: 'a', label: 'One' }, { value: 'b', label: 'Two' }]} onChange={change} /></View>
      </Modal>,
    )
  })
  const root = tree!.root
  // React Native's test double for a view measures nothing.
  for (const { instance } of root.findAll((node) => Boolean(node.instance?.measure))) {
    instance.measure = (done: (...at: number[]) => void) => done(0, 0, 300, 40, 20, 100)
  }
  act(() => host(root, 'combobox')[0].props.onClick({}))
  return { root, change, close }
}

test('a select lists its options over the dialog and reports the one pressed', () => {
  const { root, change } = open()
  const options = host(root, 'option')
  expect(options.map((node) => [node.props.accessibilityLabel ?? node.props['aria-label'], node.props.accessibilityState.selected]))
    .toEqual([['One', true], ['Two', false]])
  act(() => options[1].props.onClick({}))
  expect(change).toHaveBeenCalledWith('b')
  expect(host(root, 'option')).toHaveLength(0)
})

test('the back button closes an open select before the dialog under it', () => {
  const { root, close } = open()
  expect(host(root, 'option')).toHaveLength(2)
  const back = () => act(() => root.findByType(NativeModal).props.onRequestClose())
  back()
  expect(host(root, 'option')).toHaveLength(0)
  expect(close).not.toHaveBeenCalled()
  back()
  expect(close).toHaveBeenCalledTimes(1)
})
