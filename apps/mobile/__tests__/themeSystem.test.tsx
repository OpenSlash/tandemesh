import { act, create } from 'react-test-renderer'
import { Appearance } from 'react-native'
import { ThemeProvider, light, useTheme } from '../src/lib/theme'

jest.mock('../src/lib/preferences', () => ({ loadPreference: async () => null, savePreference: async () => {} }))
// iOS sends no event when the device already looks as the app did, so this is all React Native knows.
jest.mock('react-native/Libraries/Utilities/useColorScheme', () => ({ __esModule: true, default: () => jest.requireActual('react-native').Appearance.getColorScheme() }))

test('going from Light to System on a light device stays light', async () => {
  let theme!: ReturnType<typeof useTheme>
  const Probe = () => { theme = useTheme(); return null }
  await act(async () => { create(<ThemeProvider><Probe /></ThemeProvider>) })
  await act(async () => theme.setMode('light'))
  jest.spyOn(Appearance, 'getColorScheme').mockReturnValue('unspecified')
  await act(async () => theme.setMode('system'))
  expect(theme.colors).toBe(light)
})
