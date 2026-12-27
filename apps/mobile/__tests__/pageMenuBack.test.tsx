import { BackHandler } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { PageMenu } from '../src/components/PageHeaderActions'
import type { PageHeaderState } from '../src/lib/PageHeader'

jest.mock('lucide-react-native', () => new Proxy({ __esModule: true }, { get: (_target, key) => (key === '__esModule' ? true : 'Icon') }))
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))

const header: PageHeaderState = {
  title: 'Chat', menuLabel: 'More', menu: [{ key: 'preview', label: 'Preview', symbol: 'globe', icon: 'preview' }],
  onPrimary: jest.fn(), onPick: jest.fn(), onMenu: jest.fn(),
}

test('the system back closes an open menu before the page under it', () => {
  // As React Native calls them: the latest first, until one handles the press.
  const handlers: (() => boolean | null | undefined)[] = []
  jest.spyOn(BackHandler, 'addEventListener').mockImplementation((_event, handler) => {
    handlers.push(handler)
    return { remove: () => { handlers.splice(handlers.indexOf(handler), 1) } }
  })
  const back = () => [...handlers].reverse().some((handler) => handler())
  const leavePage = jest.fn(() => true)
  BackHandler.addEventListener('hardwareBackPress', leavePage)

  let view!: ReactTestRenderer
  const close = jest.fn()
  act(() => { view = create(<PageMenu header={header} onClose={jest.fn()} />) })
  act(() => view.update(<PageMenu header={header} onClose={close} />))
  back()
  expect(close).toHaveBeenCalledTimes(1)
  expect(leavePage).not.toHaveBeenCalled()

  act(() => view.unmount())
  back()
  expect(leavePage).toHaveBeenCalledTimes(1)
})
