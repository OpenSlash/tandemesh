import { Platform, StyleSheet } from 'react-native'

type CameraKit = typeof import('react-native-camera-kit')

interface Props {
  onReadCode: (event: { nativeEvent?: { codeStringValue?: string } }) => void
  onError: (message: string) => void
}

/** The camera feed that reads the pairing code on iOS; the other platforms bring their own scanner. */
export function PairingCamera({ onReadCode, onError }: Props) {
  // Required here, not imported: the library throws as it loads where its native side is
  // not linked, and Metro leaves this branch out of the other platforms' bundles.
  const kit: CameraKit | null = Platform.OS === 'ios' ? require('react-native-camera-kit') : null
  if (!kit) return null
  const { Camera, CameraType } = kit
  return (
    <Camera
      style={StyleSheet.absoluteFill}
      cameraType={CameraType.Back}
      scanBarcode
      scanThrottleDelay={500}
      allowedBarcodeTypes={['qr']}
      onReadCode={onReadCode}
      onError={(event) => onError(event.nativeEvent.errorMessage)}
    />
  )
}
