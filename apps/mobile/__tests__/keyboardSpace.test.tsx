import renderer, { act } from 'react-test-renderer'
import { Keyboard, View } from 'react-native'
import { KeyboardSpace } from '../src/components/KeyboardSpace'

type Listener = (event: { endCoordinates: { screenY: number } }) => void
const listeners: Record<string, Listener> = {}
// A page under a 100 pt header, ending 34 pt above the bottom of an 812 pt window.
let frame = { y: 100, height: 678 }

beforeEach(() => {
  frame = { y: 100, height: 678 }
  jest.spyOn(Keyboard, 'isVisible').mockReturnValue(false)
  jest.spyOn(Keyboard, 'addListener').mockImplementation(((name: string, listener: Listener) => {
    listeners[name] = listener
    return { remove: () => delete listeners[name] }
  }) as never)
})
afterEach(() => jest.restoreAllMocks())

function render() {
  let tree!: renderer.ReactTestRenderer
  act(() => {
    tree = renderer.create(<KeyboardSpace style={{ flex: 1 }} />)
  })
  const view = tree.root.findByType(View)
  view.instance.measureInWindow = (done: (...at: number[]) => void) => done(0, frame.y, 375, frame.height)
  return { padding: () => Object.assign({}, ...[tree.root.findByType(View).props.style].flat(3)).paddingBottom, view }
}
const show = (screenY: number) => act(() => listeners.keyboardWillShow({ endCoordinates: { screenY } }))

test('leaves only the part the keyboard covers, header and bottom inset included', () => {
  const { padding } = render()
  expect(padding()).toBe(0)
  show(476)
  expect(padding()).toBe(302)
  act(() => listeners.keyboardWillHide({ endCoordinates: { screenY: 812 } }))
  expect(padding()).toBe(0)
})

test('fits again when the page moves with the keyboard up', () => {
  frame = { y: 0, height: 678 }
  const { padding, view } = render()
  show(476)
  expect(padding()).toBe(202)
  frame = { y: 100, height: 678 }
  act(() => view.props.onLayout({}))
  expect(padding()).toBe(302)
})
