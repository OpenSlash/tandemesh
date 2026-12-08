import type { PropsWithChildren } from 'react'
import { Platform, StyleSheet, View } from 'react-native'
import { useTheme } from '../lib/theme'

const SafeAreaView =
  (Platform.OS as string) === 'harmony'
    ? View
    : // Loaded lazily so HarmonyOS never initializes the native module.
      (require('react-native-safe-area-context').SafeAreaView as typeof View)

// The home indicator's area at the bottom; a Screen already pads for it.
export const useBottomInset: () => number =
  (Platform.OS as string) === 'harmony'
    ? () => 0
    : () => (require('react-native-safe-area-context').useSafeAreaInsets() as { bottom: number }).bottom

// Height of the status bar area, for overlays that sit outside a Screen.
export const useTopInset: () => number =
  (Platform.OS as string) === 'harmony'
    ? () => 32
    : () => (require('react-native-safe-area-context').useSafeAreaInsets() as { top: number }).top

export function Screen({ children }: PropsWithChildren) {
  const { colors } = useTheme()
  return (
    <SafeAreaView style={[styles.screen, { backgroundColor: colors.bg }]}>{children}</SafeAreaView>
  )
}

const styles = StyleSheet.create({
  screen: {
    flex: 1,
    paddingTop: (Platform.OS as string) === 'harmony' ? 24 : 0,
  },
})
