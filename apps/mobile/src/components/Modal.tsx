import { Modal as NativeModal, type ModalProps } from 'react-native'

// On iOS a Modal allows only portrait unless told otherwise, so opening one on a
// phone on its side or a tablet turned the whole app upright.
const ALL_ORIENTATIONS: ModalProps['supportedOrientations'] = [
  'portrait',
  'portrait-upside-down',
  'landscape-left',
  'landscape-right',
]

/** React Native's Modal, in every orientation the app supports. Use it instead of the original. */
export function Modal(props: ModalProps) {
  return <NativeModal supportedOrientations={ALL_ORIENTATIONS} {...props} />
}
