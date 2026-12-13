import { KeyboardAvoidingView, Modal as NativeModal, Platform, StyleSheet, type ModalProps } from 'react-native'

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
 */
export function Modal({ children, ...props }: ModalProps) {
  const spread = Platform.OS === 'android' && props.transparent === true
  return (
    <NativeModal
      supportedOrientations={ALL_ORIENTATIONS}
      statusBarTranslucent={spread}
      navigationBarTranslucent={spread}
      {...props}
    >
      {spread ? (
        <KeyboardAvoidingView style={styles.fill} behavior="padding">
          {children}
        </KeyboardAvoidingView>
      ) : (
        children
      )}
    </NativeModal>
  )
}

const styles = StyleSheet.create({ fill: { flex: 1 } })
