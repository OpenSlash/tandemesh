import { BackHandler, Linking, Platform, Text } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { PrivacyGate } from '../src/components/PrivacyGate'
import { privacyURL } from '../src/lib/privacy'

const mockStore = new Map<string, string>()
jest.mock('../src/lib/preferences', () => ({
  loadPreference: async (key: string) => mockStore.get(key) ?? null,
  savePreference: async (key: string, value: string) => void mockStore.set(key, value),
}))
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: (key: string) => key, lang: 'zh' }) }))

let view: ReactTestRenderer
const system = Platform.OS

async function launch(os: string) {
  Platform.OS = os as typeof Platform.OS
  await act(async () => { view = create(<PrivacyGate><Text>the app</Text></PrivacyGate>) })
}
const shows = (text: string) => view.root.findAll((node) => node.props.children === text).length > 0
const press = (text: string) =>
  act(async () => {
    let node = view.root.findAll((n) => n.props.children === text)[0]
    while (!node.props.onPress) node = node.parent!
    node.props.onPress()
  })

beforeEach(() => mockStore.clear())
afterEach(async () => {
  await act(async () => view.unmount())
  Platform.OS = system
  jest.restoreAllMocks()
})

test.each(['harmony', 'android'])('%s asks before the app starts, and only once', async (os) => {
  await launch(os)
  expect(shows('privacy.title')).toBe(true)
  expect(shows('the app')).toBe(false)

  await press('privacy.accept')
  expect(shows('the app')).toBe(true)

  await act(async () => view.unmount())
  await launch(os)
  expect(shows('the app')).toBe(true)
})

test('disagreeing closes the app and asks again next time', async () => {
  const exit = jest.spyOn(BackHandler, 'exitApp').mockImplementation(() => undefined)
  await launch('harmony')
  await press('privacy.decline')
  expect(exit).toHaveBeenCalled()
  expect(mockStore.size).toBe(0)
})

test('the policy opens in the language shown', async () => {
  const open = jest.spyOn(Linking, 'openURL').mockResolvedValue(true)
  await launch('harmony')
  await press('privacy.read')
  expect(open).toHaveBeenCalledWith('https://tandemesh.com/zh/privacy/')
  expect(privacyURL('en')).toBe('https://tandemesh.com/privacy/')
  expect(privacyURL('zh-Hant')).toBe('https://tandemesh.com/zh-hant/privacy/')
})

test('iOS starts the app without asking', async () => {
  await launch('ios')
  expect(shows('the app')).toBe(true)
})
