import { useCallback, useEffect, useRef, useState, type PropsWithChildren } from 'react'
import { Keyboard, LayoutAnimation, Platform, View, type KeyboardEvent, type LayoutChangeEvent, type StyleProp, type ViewStyle } from 'react-native'

interface Props {
  style?: StyleProp<ViewStyle>
  /** HarmonyOS lifts the page for its own text inputs, but not for a web page's. */
  webInput?: boolean
  onLayout?: (event: LayoutChangeEvent) => void
}

/**
 * A page that ends where the keyboard begins. React Native's KeyboardAvoidingView
 * takes its place from its parent, so under a native header it came up short by the
 * header's height. This one asks for its place in the window when the keyboard moves,
 * and again when it is laid out: a pushed page learns its header's height late.
 * Android shrinks the window by itself.
 */
export function KeyboardSpace({ style, webInput = false, onLayout, children }: PropsWithChildren<Props>) {
  const ios = Platform.OS === 'ios'
  const enabled = ios || (webInput && (Platform.OS as string) === 'harmony')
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
      style={[style, enabled && { paddingBottom: space }]}
      onLayout={(event) => {
        if (keyboardTop.current !== null) fit()
        onLayout?.(event)
      }}
    >
      {children}
    </View>
  )
}
