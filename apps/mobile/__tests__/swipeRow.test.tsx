import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { FlatList, PanResponder, Text, type PanResponderCallbacks } from 'react-native'
import { SwipeList, SwipeRow } from '../src/components/SwipeRow'

jest.mock('../src/lib/SessionContext', () => ({ useConnectivity: () => ({ offline: false, reconnects: 0 }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: { bg: '#fff' } }) }))

let pan: PanResponderCallbacks
let tree: ReactTestRenderer

const list = (rows: string[]) => (
  <SwipeList
    data={rows}
    keyExtractor={(row) => row}
    renderItem={({ item }) => <SwipeRow actions={[{ label: 'Close', color: '#f00', onPress: () => {} }]}><Text>{item}</Text></SwipeRow>}
  />
)
const scrolls = () => tree.root.findByType(FlatList).props.scrollEnabled
const claims = (dx: number, dy: number) => pan.onMoveShouldSetPanResponder?.({} as never, { dx, dy } as never)
const grant = () => act(() => pan.onPanResponderGrant?.({} as never, {} as never))

beforeEach(() => {
  jest.useFakeTimers()
  const original = PanResponder.create
  jest.spyOn(PanResponder, 'create').mockImplementation((config) => {
    // Only the first render's responder is the one the row keeps.
    pan ??= config
    return original(config)
  })
  pan = undefined as never
  act(() => { tree = create(list(['terminal'])) })
})

afterEach(() => {
  act(() => tree.unmount())
  jest.restoreAllMocks()
  jest.useRealTimers()
})

test('a slanted swipe is known before iOS starts scrolling at 10 points', () => {
  expect(claims(-8, 6)).toBe(true)
})

test('moving mostly up or down stays with the list', () => {
  expect(claims(-8, 12)).toBe(false)
})

test('a closed row leaves a swipe to the right alone', () => {
  expect(claims(20, 0)).toBe(false)
})

test('the list stands still until the swipe ends', () => {
  expect(scrolls()).toBe(true)
  grant()
  expect(scrolls()).toBe(false)
  expect(pan.onPanResponderTerminationRequest?.({} as never, {} as never)).toBe(false)
  act(() => pan.onPanResponderRelease?.({} as never, { dx: -100, vx: 0 } as never))
  expect(scrolls()).toBe(true)
})

test('the list scrolls again when the swiped row goes away', () => {
  grant()
  act(() => tree.update(list([])))
  expect(scrolls()).toBe(true)
})
