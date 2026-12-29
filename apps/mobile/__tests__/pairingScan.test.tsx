import type { ReactNode } from 'react'
import { Alert, PermissionsAndroid, Platform, TurboModuleRegistry } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { exchangePairing } from '../src/lib/api'
import { PairingProvider, usePairing } from '../src/lib/PairingContext'

// As in the Android app, where the library is not linked: loading it at all is a crash at start.
jest.mock('react-native-camera-kit', () => {
  throw new Error('react-native-camera-kit was loaded on Android')
})
jest.mock('../src/components/Modal', () => ({ Modal: ({ children }: { children: ReactNode }) => children }))
jest.mock('../src/lib/device', () => ({ defaultDeviceName: jest.fn().mockResolvedValue('Phone') }))
jest.mock('../src/lib/tailnet', () => ({ prepareTailnet: jest.fn() }))
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
jest.mock('../src/lib/api', () => ({ ...jest.requireActual('../src/lib/api'), exchangePairing: jest.fn() }))

const original = Platform.OS
const scan = jest.fn()
const onPaired = jest.fn()
let screen: ReactTestRenderer
let pairing: ReturnType<typeof usePairing>
function Probe() {
  pairing = usePairing()
  return null
}
const open = () => act(async () => pairing.openScanner())

beforeEach(async () => {
  Platform.OS = 'android'
  jest.spyOn(TurboModuleRegistry, 'get').mockReturnValue({ scan } as never)
  jest.spyOn(PermissionsAndroid, 'request').mockResolvedValue('granted')
  jest.mocked(exchangePairing).mockResolvedValue({ token: 'device-token' } as never)
  await act(async () => {
    screen = create(<PairingProvider onPaired={onPaired}><Probe /></PairingProvider>)
  })
})
afterEach(() => {
  act(() => screen.unmount())
  Platform.OS = original
  jest.restoreAllMocks()
  jest.clearAllMocks()
})

test('Android pairs with the code its own scanner read', async () => {
  scan.mockResolvedValue('tandemesh://pair?host=http://192.168.1.10:8080&code=ABCD-EFGH')
  await open()
  expect(scan).toHaveBeenCalledWith('pair.scanTitle')
  expect(exchangePairing).toHaveBeenCalledWith('http://192.168.1.10:8080', expect.any(String), 'Phone', 'android', false)
  expect(onPaired).toHaveBeenCalled()
})

test('a code that is not for pairing is reported', async () => {
  scan.mockResolvedValue('https://example.com')
  await open()
  expect(pairing.scanError).toBe('pair.notPairingCode')
  expect(exchangePairing).not.toHaveBeenCalled()
})

test('going back without scanning changes nothing', async () => {
  scan.mockResolvedValue('')
  await open()
  expect(pairing.scanError).toBe('')
  expect(exchangePairing).not.toHaveBeenCalled()
})

test('the scanner stays closed without camera permission', async () => {
  jest.mocked(PermissionsAndroid.request).mockResolvedValue('denied')
  await open()
  expect(scan).not.toHaveBeenCalled()
  expect(pairing.scanError).toBe('pair.cameraDenied')
})

test('a pairing the phone cannot save is reported', async () => {
  const alert = jest.spyOn(Alert, 'alert').mockImplementation(() => undefined)
  onPaired.mockRejectedValueOnce(new Error('error saving key'))
  scan.mockResolvedValue('tandemesh://pair?host=http://192.168.1.10:8080&code=ABCD-EFGH')
  await open()
  expect(pairing.error).toBe('pair.saveFailed')
  expect(alert).toHaveBeenCalledWith('live.errorTitle', 'pair.saveFailed')
  expect(exchangePairing).toHaveBeenCalledTimes(1)
})
