jest.mock('react-native', () => ({ NativeModules: {} }))
jest.mock('../src/lib/preferences', () => ({ loadPreference: async () => null, savePreference: async () => {} }))

import { matchLanguage, translate } from '../src/lib/i18n'

test.each([
  ['en-US', 'en'],
  ['zh-Hans-CN', 'zh'],
  ['zh_CN', 'zh'],
  // Until Traditional Chinese has its own messages, it reads Simplified.
  ['zh-Hant-TW', 'zh'],
  ['zh_HK', 'zh'],
  ['sw-KE', undefined],
])('%s reads %s', (tag, want) => {
  expect(matchLanguage(tag)).toBe(want)
})

test('fills every placeholder', () => {
  expect(translate('en', 'notice.run.succeeded', { subject: 'Fix paging' })).toBe('Done: Fix paging')
})
