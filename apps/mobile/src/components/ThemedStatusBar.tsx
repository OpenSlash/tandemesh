import { Platform, StatusBar } from 'react-native'
import { useTheme } from '../lib/theme'

export function ThemedStatusBar() {
  const { isDark, colors } = useTheme()
  return (
    <StatusBar
      barStyle={isDark ? 'light-content' : 'dark-content'}
      // On HarmonyOS the page draws under the status bar, as iOS does: a coloured bar
      // would cover the top of a page header, so it stays clear there.
      backgroundColor={(Platform.OS as string) === 'harmony' ? 'transparent' : colors.bg}
    />
  )
}
