import { Children, cloneElement, isValidElement, useCallback, useEffect, useRef, useState, type PropsWithChildren } from 'react'
import { Keyboard, LayoutAnimation, Platform, View, type KeyboardEvent, type LayoutChangeEvent } from 'react-native'

interface Props {
  className?: string
  /** The page is a ScrollView with `automaticallyAdjustKeyboardInsets`, which only iOS knows. */
  iosAdjusts?: boolean
  onLayout?: (event: LayoutChangeEvent) => void
}

// What React Native's KeyboardAvoidingView gives its children on HarmonyOS: a ScrollView
// that sees it grow scrolls the focused input into view.
const SCROLL_TO_INPUT = '__keyboardAvoidingViewBottomHeight'

/**
 * A page that ends where the keyboard begins. React Native's KeyboardAvoidingView
 * takes its place from its parent, so under a native header it came up short by the
 * header's height. This one asks for its place in the window when the keyboard moves,
 * and again when it is laid out: a pushed page learns its header's height late.
 * Android shrinks the window by itself; iOS and HarmonyOS lay the keyboard over it.
 */
export function KeyboardSpace({ className, iosAdjusts = false, onLayout, children }: PropsWithChildren<Props>) {
  const ios = Platform.OS === 'ios'
  const harmony = (Platform.OS as string) === 'harmony'
  const enabled = harmony || (ios && !iosAdjusts)
  const view = useRef<View>(null)
  const keyboardTop = useRef<number | null>(null)
  const [space, setSpace] = useState(0)

  const fit = useCallback((event?: KeyboardEvent) => {
    const apply = (next: number) => {
      if (event?.duration && event.easing) {
        const duration = Math.max(event.duration, 10)
        LayoutAnimation.configureNext({ duration, update: { duration, type: LayoutAnimation.Types[event.easing] ?? 'keyboard' } })
      }
      setSpace(next)
    }
    if (keyboardTop.current === null) return apply(0)
    view.current?.measureInWindow((_x, y, _width, height) => {
      // The keyboard may have gone while this was measured.
      if (keyboardTop.current !== null) apply(Math.max(0, y + height - keyboardTop.current))
    })
  }, [])

  useEffect(() => {
    if (!enabled) return
    // iOS reports 0 when it cross-fades the keyboard and has no place to give.
    const top = (screenY?: number) => screenY || null
    if (Keyboard.isVisible()) {
      keyboardTop.current = top(Keyboard.metrics()?.screenY)
      fit()
    }
    const show = Keyboard.addListener(ios ? 'keyboardWillShow' : 'keyboardDidShow', (event) => {
      keyboardTop.current = top(event.endCoordinates.screenY)
      fit(event)
    })
    const hide = Keyboard.addListener(ios ? 'keyboardWillHide' : 'keyboardDidHide', (event) => {
      keyboardTop.current = null
      fit(event)
    })
    return () => {
      show.remove()
      hide.remove()
    }
  }, [enabled, ios, fit])

  return (
    <View
      ref={view}
      collapsable={false}
      className={className}
      style={enabled ? { paddingBottom: space } : undefined}
      onLayout={(event) => {
        if (keyboardTop.current !== null) fit()
        onLayout?.(event)
      }}
    >
      {harmony ? Children.map(children, (child) => (isValidElement(child) ? cloneElement(child, { [SCROLL_TO_INPUT]: space } as object) : child)) : children}
    </View>
  )
}
