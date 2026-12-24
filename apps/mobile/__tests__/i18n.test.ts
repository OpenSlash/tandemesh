jest.mock('react-native', () => ({ NativeModules: {} }))
jest.mock('../src/lib/preferences', () => ({ loadPreference: async () => null, savePreference: async () => {} }))
// NativeWind's needs the real React Native.
jest.mock('nativewind/jsx-runtime', () => jest.requireActual('react/jsx-runtime'))

import { matchLanguage, translate } from '../src/lib/i18n'

test.each([
  ['en-US', 'en'],
  ['zh-Hans-CN', 'zh'],
  ['zh_CN', 'zh'],
  ['zh-Hant-TW', 'zh-Hant'],
  ['zh_HK', 'zh-Hant'],
  ['zh-TW', 'zh-Hant'],
  ['ja-JP', 'ja'],
  ['ko_KR', 'ko'],
  ['fr-CA', 'fr'],
  ['de-AT', 'de'],
  ['sw-KE', undefined],
])('%s reads %s', (tag, want) => {
  expect(matchLanguage(tag)).toBe(want)
})

test('fills every placeholder', () => {
  expect(translate('en', 'notice.run.succeeded', { subject: 'Fix paging' })).toBe('Done: Fix paging')
})
