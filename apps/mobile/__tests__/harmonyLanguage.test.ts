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
// NativeWind's needs the real React Native.
jest.mock('nativewind/jsx-runtime', () => jest.requireActual('react/jsx-runtime'))

import { detectLang, formatDate, formatTime, translate } from '../src/lib/i18n'

test('HarmonyOS shows the language of the phone', () => {
  mockOS = 'harmony'
  expect(detectLang()).toBe('zh')
})

test('other systems keep their own way of finding it', () => {
  mockOS = 'android'
  expect(detectLang()).toBe('en')
})

test('counts, dates and times work without Intl', () => {
  const saved = globalThis.Intl
  // @ts-expect-error HarmonyOS has no Intl
  delete globalThis.Intl
  try {
    expect(translate('en', 'runs.count', { count: 1 })).toBe('1 run')
    expect(translate('en', 'runs.count', { count: 2 })).toBe('2 runs')
    const at = new Date(2026, 11, 3, 9, 5)
    expect(formatDate(at)).toBe('12/3')
    expect(formatTime(at)).toBe('09:05')
  } finally {
    globalThis.Intl = saved
  }
})
