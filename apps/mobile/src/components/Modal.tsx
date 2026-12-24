import { useId, useMemo, useRef } from 'react'
import { KeyboardAvoidingView, Modal as NativeModal, Platform, StyleSheet, type ModalProps } from 'react-native'
import { PortalHost } from '@rn-primitives/portal'
import { ModalLayerContext } from '../lib/modalLayer'

// On iOS a Modal allows only portrait unless told otherwise, so opening one on a
// phone on its side or a tablet turned the whole app upright.
const ALL_ORIENTATIONS: ModalProps['supportedOrientations'] = [
  'portrait',
  'portrait-upside-down',
  'landscape-left',
  'landscape-right',
]

/**
 * React Native's Modal, in every orientation the app supports. Use it instead of the original.
 * On Android a see-through modal also spreads under the system bars, so its backdrop
 * covers the whole screen as it does on iOS rather than leaving the bars and a
 * landscape camera cutout uncovered. Such a window no longer shrinks for the keyboard,
 * so its content moves up by itself instead.
 * Menus opened inside it are drawn over its content; see lib/modalLayer.
 */
export function Modal({ children, onRequestClose, ...props }: ModalProps) {
  const hostName = useId()
  const closeMenu = useRef<(() => void) | null>(null)
  const layer = useMemo(() => ({ hostName, closeMenu }), [hostName])
  const spread = Platform.OS === 'android' && props.transparent === true
  return (
    <NativeModal
      supportedOrientations={ALL_ORIENTATIONS}
      statusBarTranslucent={spread}
      navigationBarTranslucent={spread}
      {...props}
      onRequestClose={(event) => (closeMenu.current ? closeMenu.current() : onRequestClose?.(event))}
    >
      <ModalLayerContext.Provider value={layer}>
        {spread ? (
          <KeyboardAvoidingView style={styles.fill} behavior="padding">
            {children}
          </KeyboardAvoidingView>
        ) : (
          children
        )}
        <PortalHost name={hostName} />
      </ModalLayerContext.Provider>
    </NativeModal>
  )
}

const styles = StyleSheet.create({ fill: { flex: 1 } })
