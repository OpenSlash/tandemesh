jest.mock('react-native', () => ({ Platform: { OS: 'ios' }, NativeModules: {}, TurboModuleRegistry: { get: () => undefined } }))
jest.mock('../src/lib/preferences', () => ({ loadPreference: async () => null, savePreference: async () => undefined }))

import { modelName, pairingName } from '../src/lib/device'

test('names iPhones from their identifiers and keeps other names', () => {
  expect(modelName('iPhone13,1', 'iPhone')).toBe('iPhone 12 mini')
  expect(modelName('iPhone99,9', 'iPhone')).toBe('iPhone')
  expect(modelName('iPad13,4', 'iPhone')).toBe('iPad')
  expect(modelName('HUAWEI Mate 60 Pro', 'HarmonyOS')).toBe('HUAWEI Mate 60 Pro')
  expect(modelName('', 'Android')).toBe('Android')
})

test("prefers the user's own name and tells same-model phones apart by suffix", () => {
  expect(pairingName({ name: 'Jairo Pixel', model: 'Google Pixel 8' }, '4f2a', 'Android')).toBe('Jairo Pixel')
  expect(pairingName({ model: 'iPhone13,1' }, '4f2a', 'iPhone')).toBe('iPhone 12 mini · 4f2a')
  expect(pairingName({}, '9c1e', 'Android')).toBe('Android · 9c1e')
})
