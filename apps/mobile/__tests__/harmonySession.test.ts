import { loadSession } from '../src/lib/session'

const mockSecureGet = jest.fn()
const mockLegacyGet = jest.fn()
jest.mock('react-native', () => ({
  Platform: { OS: 'harmony' },
  NativeModules: {},
  TurboModuleRegistry: { get: () => null },
}))
jest.mock('@react-native-ohos/react-native-secure-key-store', () => ({
  default: { get: () => mockSecureGet(), set: async () => { throw new Error('store failed') } },
}), { virtual: true })
jest.mock('@react-native-ohos/async-storage', () => ({
  default: { getItem: () => mockLegacyGet(), removeItem: jest.fn() },
}), { virtual: true })

const saved = JSON.stringify({ host: 'https://plane.invalid', token: 't' })
// What the store rejects with when it has no entry.
const missing = new Error('{"code":1,"message":"{\\"code\\":404,\\"message\\":\\"key does not present\\"}"}')

test('a store that is not ready is an error, not a missing pairing', async () => {
  mockSecureGet.mockRejectedValue(new Error('{"code":1,"message":"Preferences not initialized"}'))
  await expect(loadSession()).rejects.toThrow('not initialized')
})

test('no entry anywhere means unpaired', async () => {
  mockSecureGet.mockRejectedValue(missing)
  mockLegacyGet.mockResolvedValue(null)
  await expect(loadSession()).resolves.toBeNull()
})

test('an old entry is used even when it cannot be moved', async () => {
  mockSecureGet.mockRejectedValue(missing)
  mockLegacyGet.mockResolvedValue(saved)
  await expect(loadSession()).resolves.toMatchObject({ token: 't' })
})
