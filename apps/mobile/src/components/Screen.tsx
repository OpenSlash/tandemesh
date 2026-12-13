import { createContext, useContext, type PropsWithChildren } from 'react'
import { Platform, StatusBar, StyleSheet, View } from 'react-native'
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

// HarmonyOS has no safe-area insets for React Native, but RNOH measures the status bar
// from the window's avoid area, in vp. 32 is a fallback for when it cannot.
export const HARMONY_STATUS_BAR = ((Platform.OS as string) === 'harmony' ? StatusBar.currentHeight : undefined) ?? 32

// Height of the status bar area, for overlays that sit outside a Screen.
export const useTopInset: () => number =
  (Platform.OS as string) === 'harmony'
    ? () => HARMONY_STATUS_BAR
    : () => (require('react-native-safe-area-context').useSafeAreaInsets() as { top: number }).top

// The notch's sides when a phone lies on its side.
export const useSideInsets: () => { left: number; right: number } =
  (Platform.OS as string) === 'harmony'
    ? () => ({ left: 0, right: 0 })
    : () => require('react-native-safe-area-context').useSafeAreaInsets() as { left: number; right: number }

/** True inside a ContentColumn, which keeps clear of the sides already. */
export const SidesHandled = createContext(false)
const TOP_AND_BOTTOM = { edges: ['top', 'bottom'] }

export function Screen({ children }: PropsWithChildren) {
  const { colors } = useTheme()
  // The native view pads by the window's insets wherever it sits, so beside the
  // tab rail it would pad for a notch that the rail already clears.
  const edges = useContext(SidesHandled) ? TOP_AND_BOTTOM : {}
  return (
    <SafeAreaView style={[styles.screen, { backgroundColor: colors.bg }]} {...edges}>
      {children}
    </SafeAreaView>
  )
}

const styles = StyleSheet.create({
  screen: {
    flex: 1,
    paddingTop: (Platform.OS as string) === 'harmony' ? 24 : 0,
  },
})
