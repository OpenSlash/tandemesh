import { createContext, useContext, useEffect, useState, type PropsWithChildren } from 'react'
import { DeviceEventEmitter, Platform, StatusBar, StyleSheet, TurboModuleRegistry, View, type TurboModule } from 'react-native'
import { useTheme } from '../lib/theme'

const SafeAreaView =
  (Platform.OS as string) === 'harmony'
    ? View
    : // Loaded lazily so HarmonyOS never initializes the native module.
      (require('react-native-safe-area-context').SafeAreaView as typeof View)

interface HarmonySafeArea extends TurboModule {
  getInitialInsets(): { bottom: number }
}

// RNOH measures the gesture bar for React Native's own SafeAreaView. Folding, turning
// the device or changing the navigation style changes it.
let harmonyBottom = 0
if ((Platform.OS as string) === 'harmony') {
  harmonyBottom = TurboModuleRegistry.get<HarmonySafeArea>('SafeAreaTurboModule')?.getInitialInsets().bottom ?? 28
  DeviceEventEmitter.addListener('SAFE_AREA_INSETS_CHANGE', (insets: { bottom: number }) => {
    harmonyBottom = insets.bottom
  })
}

function useHarmonyBottomInset() {
  const [bottom, setBottom] = useState(harmonyBottom)
  useEffect(() => {
    setBottom(harmonyBottom)
    const changed = DeviceEventEmitter.addListener('SAFE_AREA_INSETS_CHANGE', (insets: { bottom: number }) => setBottom(insets.bottom))
    return () => changed.remove()
  }, [])
  return bottom
}

// The home indicator's area at the bottom; a Screen already pads for it, except on HarmonyOS.
export const useBottomInset: () => number =
  (Platform.OS as string) === 'harmony'
    ? useHarmonyBottomInset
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

/**
 * The pages, below a strip that takes the status bar's area while `shifted`. Insets are
 * measured again there, so the pages stop padding for a status bar they no longer touch;
 * HarmonyOS pads by a constant, which slides under the strip instead.
 */
export function BelowTop({ shifted, children }: PropsWithChildren<{ shifted: boolean }>) {
  if ((Platform.OS as string) === 'harmony') {
    return <View style={[styles.fill, { marginTop: shifted ? -HARMONY_STATUS_BAR : 0 }]}>{children}</View>
  }
  const { SafeAreaProvider } = require('react-native-safe-area-context') as typeof import('react-native-safe-area-context')
  return <SafeAreaProvider style={styles.fill}>{children}</SafeAreaProvider>
}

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
  fill: { flex: 1 },
  screen: {
    flex: 1,
    paddingTop: (Platform.OS as string) === 'harmony' ? 24 : 0,
  },
})
