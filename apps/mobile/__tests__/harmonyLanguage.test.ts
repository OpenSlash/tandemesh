let mockOS = 'harmony'
jest.mock('react-native', () => ({
  Platform: {
    get OS() {
      return mockOS
    },
  },
  NativeModules: {},
  I18nManager: { getConstants: () => ({ isRTL: false, localeIdentifier: 'zh-Hans-CN' }) },
}))

import { detectLang } from '../src/lib/i18n'

test('HarmonyOS shows the language of the phone', () => {
  mockOS = 'harmony'
  expect(detectLang()).toBe('zh')
})

test('other systems keep their own way of finding it', () => {
  mockOS = 'android'
  expect(detectLang()).toBe('en')
})
