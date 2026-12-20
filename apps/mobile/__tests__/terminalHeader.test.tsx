import { Keyboard } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { useTerminalHeader } from '../src/navigation/useTerminalHeader'

const mockListeners = new Map<string, () => void>()
const mockNavigation = { setOptions: jest.fn() }
const mockLayout = { compactRail: true }
jest.mock('@react-navigation/native', () => ({ useNavigation: () => mockNavigation }))
jest.mock('../src/lib/layout', () => ({ useLayout: () => mockLayout }))
jest.mock('react-native', () => ({
  Platform: { OS: 'android' },
  Keyboard: {
    isVisible: jest.fn(),
    addListener: (event: string, callback: () => void) => {
      mockListeners.set(event, callback)
      return { remove: () => mockListeners.delete(event) }
    },
  },
}))

function Screen({ focused }: { focused: boolean }) {
  useTerminalHeader(focused)
  return null
}

test('Android only hides the terminal header while typing on a focused short landscape screen', () => {
  jest.mocked(Keyboard.isVisible).mockReturnValue(false)
  let view: ReactTestRenderer
  const header = (headerShown: boolean) => expect(mockNavigation.setOptions).toHaveBeenLastCalledWith({ headerShown })
  act(() => { view = create(<Screen focused />) })
  header(true)
  act(() => mockListeners.get('keyboardDidShow')!())
  header(false)
  act(() => mockListeners.get('keyboardDidHide')!())
  header(true)
  act(() => mockListeners.get('keyboardDidShow')!())
  mockLayout.compactRail = false
  act(() => view.update(<Screen focused />))
  header(true)
  expect(mockListeners.size).toBe(0)
  mockLayout.compactRail = true
  jest.mocked(Keyboard.isVisible).mockReturnValue(true)
  act(() => view.update(<Screen focused />))
  header(false)
  act(() => view.update(<Screen focused={false} />))
  header(true)
  expect(mockListeners.size).toBe(0)
  act(() => view.unmount())
})
