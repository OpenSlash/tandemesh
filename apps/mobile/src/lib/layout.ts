import { useWindowDimensions } from 'react-native'

/**
 * From this width the tabs move to a side rail. No phone reaches it upright, but
 * every phone does on its side, as do a foldable's inner display and a tablet.
 */
export const RAIL_MIN_WIDTH = 600
/** Below this height a rail drops its labels so five tabs still fit, e.g. a phone on its side. */
export const SHORT_MAX_HEIGHT = 500
/** Content wider than this is centred: longer lines are hard to read. */
export const CONTENT_MAX_WIDTH = 760
/** Dialogs and sheets stay this narrow, centred, instead of spanning a wide window. */
export const DIALOG_WIDTH = { width: '100%', maxWidth: 560, alignSelf: 'center' } as const

export interface Layout {
  rail: boolean
  /** A rail too short for labelled tabs. */
  compactRail: boolean
}

export function layoutFor(width: number, height: number): Layout {
  const rail = width >= RAIL_MIN_WIDTH
  return { rail, compactRail: rail && height < SHORT_MAX_HEIGHT }
}

// Pre-Android 11 may underreport the landscape navigation strip. ContentColumn
// already pads the right inset, so reserve only the missing part for the keys.
export function terminalKeyInset(legacyAndroid: boolean, landscapePhone: boolean, right: number) {
  return legacyAndroid && landscapePhone ? Math.max(0, 48 - right) : 0
}

export function useLayout(): Layout {
  const { width, height } = useWindowDimensions()
  return layoutFor(width, height)
}
