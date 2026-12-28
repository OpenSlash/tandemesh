import { KeepAwakeProvider } from './src/lib/KeepAwake'
import type { PropsWithChildren } from 'react'
import { Platform, View, StyleSheet } from 'react-native'
import { TerminalSupport } from './src/lib/TerminalSupport'
import { supportsTerminalView } from './src/lib/terminal'
import HarmonyApp from './src/HarmonyApp'
import { I18nProvider } from './src/lib/i18n'
import { PrivacyGate } from './src/components/PrivacyGate'
import { ThemedStatusBar } from './src/components/ThemedStatusBar'
import { ThemeProvider, useTheme } from './src/lib/theme'

function ThemedRoot({ children }: PropsWithChildren) {
  const { colors } = useTheme()
  return (
    <View style={[styles.root, { backgroundColor: colors.bg }]}>
      <ThemedStatusBar />
      {children}
    </View>
  )
}

export default function App(props: { harmonyApi?: string }) {
  return <KeepAwakeProvider><MobileApp {...props} /></KeepAwakeProvider>
}

function MobileApp({ harmonyApi }: { harmonyApi?: string }) {
  if ((Platform.OS as string) === 'harmony') {
    return (
      <ThemeProvider>
        <I18nProvider>
          <TerminalSupport.Provider value={supportsTerminalView(Platform.OS, harmonyApi)}>
            {/* Above every state of the app: without one, the bar's text turns white. */}
            <ThemedStatusBar />
            <PrivacyGate><HarmonyApp /></PrivacyGate>
          </TerminalSupport.Provider>
        </I18nProvider>
      </ThemeProvider>
    )
  }
  // Load the native-stack app lazily so HarmonyOS never initializes
  // react-native-screens or safe-area-context native modules.
  const NativeApp = require('./src/NativeApp').default
  return (
    <ThemeProvider>
      <I18nProvider>
        <ThemedRoot>
          <PrivacyGate><NativeApp /></PrivacyGate>
        </ThemedRoot>
      </I18nProvider>
    </ThemeProvider>
  )
}

const styles = StyleSheet.create({
  root: { flex: 1 },
})
