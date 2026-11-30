import { useMemo, useRef, useState } from 'react'
import {
  ActivityIndicator,
  Alert,
  Modal,
  PermissionsAndroid,
  Platform,
  Pressable,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native'
import { Camera, CameraType } from 'react-native-camera-kit'
import { Screen } from '../components/Screen'
import { useI18n } from '../lib/i18n'
import { isNetworkError, userFacingError } from '../lib/errors'
import { useTheme, type ThemeColors } from '../lib/theme'
import { exchangePairing, parsePairingLink, type PairingHost } from '../lib/api'

interface Props {
  initialHost?: string
  initialCode?: string
  onPaired: (host: string, token: string) => void
}

export function PairScreen({ initialHost, initialCode, onPaired }: Props) {
  const defaultHost = 'http://127.0.0.1:8080'
  const [host, setHost] = useState(initialHost ?? defaultHost)
  const [code, setCode] = useState(initialCode ?? '')
  const [deviceName, setDeviceName] = useState('Tandemesh Mobile')
  const [busy, setBusy] = useState(false)
  const [scanning, setScanning] = useState(false)
  const [scanError, setScanError] = useState('')
  const [scanLocked, setScanLocked] = useState(false)
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const scanLock = useRef(false)

  const [error, setError] = useState('')

  const pairWithCandidates = async (candidates: PairingHost[], codeValue: string) => {
    setBusy(true)
    setError('')
    let lastError: unknown = null
    try {
      for (const candidate of candidates) {
        try {
          const result = await exchangePairing(candidate.url, codeValue, deviceName, Platform.OS)
          onPaired(candidate.url, result.token)
          return
        } catch (nextError) {
          lastError = nextError
        }
      }
      const message = userFacingError(lastError, t)
      setError(message)
      if (isNetworkError(lastError)) {
        Alert.alert(t('live.errorTitle'), message, [
          { text: t('common.ok'), style: 'cancel' },
          { text: t('common.retry'), onPress: () => void pairWithCandidates(candidates, codeValue) },
        ])
      }
    } finally {
      setBusy(false)
    }
  }

  const pair = () => void pairWithCandidates([{ url: host }], code)

  const openScanner = async () => {
    setScanError('')
    if (Platform.OS === 'android') {
      const granted = await PermissionsAndroid.request(PermissionsAndroid.PERMISSIONS.CAMERA)
      if (granted !== PermissionsAndroid.RESULTS.GRANTED) {
        setScanError('Camera permission is required to scan the pairing QR code.')
        return
      }
    }
    scanLock.current = false
    setScanLocked(false)
    setScanning(true)
  }

  const onReadCode = (event: { nativeEvent?: { codeStringValue?: string }; codeStringValue?: string }) => {
    if (scanLock.current) return
    const value = String(event.nativeEvent?.codeStringValue ?? event.codeStringValue ?? '').trim()
    if (!value) return
    const parsed = parsePairingLink(value)
    if (!parsed.host || !parsed.code) {
      setScanError('This is not a Tandemesh pairing QR code.')
      return
    }
    scanLock.current = true
    setScanLocked(true)
    const candidates = parsed.hosts?.length ? parsed.hosts : [{ url: parsed.host }]
    setHost(candidates[0].url)
    setCode(parsed.code)
    setScanning(false)
    void pairWithCandidates(candidates, parsed.code)
  }

  return (
    <Screen>
      <View style={styles.content}>
        <View style={styles.card}>
          <Text style={styles.brand}>Tandemesh</Text>
          <Text style={styles.title}>Pair this device</Text>
          <Text style={styles.hint}>
            Scan the QR code in desktop Settings → Mobile devices, or enter the address and code below.
          </Text>

          <Pressable style={styles.scanButton} onPress={() => void openScanner()}>
            <Text style={styles.scanButtonText}>Scan pairing QR code</Text>
          </Pressable>
          {scanError && !scanning ? <Text style={styles.error}>{scanError}</Text> : null}

          <Text style={styles.label}>Host</Text>
          <TextInput
            value={host}
            onChangeText={setHost}
            autoCapitalize="none"
            autoCorrect={false}
            placeholder="http://192.168.1.10:8080"
            placeholderTextColor="#6b7280"
            style={styles.input}
          />

          <Text style={styles.label}>Pairing code</Text>
          <TextInput
            value={code}
            onChangeText={setCode}
            autoCapitalize="characters"
            autoCorrect={false}
            placeholder="ABCD-EFGH"
            placeholderTextColor="#6b7280"
            style={styles.input}
          />

          <Text style={styles.label}>Device name</Text>
          <TextInput value={deviceName} onChangeText={setDeviceName} style={styles.input} />

          {error ? <Text style={styles.error}>{error}</Text> : null}

          <Pressable
            onPress={pair}
            disabled={busy || !host.trim() || !code.trim()}
            style={[styles.button, (busy || !host.trim() || !code.trim()) && styles.buttonDisabled]}
          >
            {busy ? <ActivityIndicator color="#0b0d12" /> : <Text style={styles.buttonText}>Pair</Text>}
          </Pressable>
        </View>
      </View>

      <Modal visible={scanning} animationType="slide" onRequestClose={() => setScanning(false)}>
        <View style={styles.scannerRoot}>
          <Camera
            style={StyleSheet.absoluteFill}
            cameraType={CameraType.Back}
            scanBarcode
            scanThrottleDelay={500}
            allowedBarcodeTypes={['qr']}
            onReadCode={onReadCode}
            onError={(event) => setScanError(event.nativeEvent.errorMessage || 'Camera failed to start.')}
          />
          <View pointerEvents="none" style={styles.scanFrame} />
          <View style={styles.scannerOverlay} pointerEvents="box-none">
            <Text style={styles.scannerTitle}>Scan the desktop QR code</Text>
            {scanError ? <Text style={styles.scannerError}>{scanError}</Text> : null}
            {scanLocked ? <Text style={styles.scannerHint}>Pairing…</Text> : null}
            <Pressable
              style={styles.scannerClose}
              onPress={() => setScanning(false)}
              disabled={scanLocked}
            >
              <Text style={styles.scannerCloseText}>Cancel</Text>
            </Pressable>
          </View>
        </View>
      </Modal>
    </Screen>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    content: { flex: 1, justifyContent: 'center', padding: 20 },
    card: { borderRadius: 16, borderWidth: 1, borderColor: c.border, backgroundColor: c.surface, padding: 20 },
    brand: { color: c.textMuted, fontSize: 13, letterSpacing: 2, textTransform: 'uppercase' },
    title: { color: c.text, fontSize: 26, fontWeight: '600', marginTop: 8 },
    hint: { color: c.textMuted, fontSize: 13, lineHeight: 19, marginTop: 8, marginBottom: 16 },
    scanButton: {
      borderRadius: 10,
      borderWidth: 1,
      borderColor: c.borderStrong,
      backgroundColor: c.surfaceAlt,
      alignItems: 'center',
      paddingVertical: 12,
      marginBottom: 6,
    },
    scanButtonText: { color: c.text, fontSize: 14, fontWeight: '600' },
    label: { color: c.textMuted, fontSize: 11, textTransform: 'uppercase', letterSpacing: 1, marginTop: 10, marginBottom: 5 },
    input: {
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.borderStrong,
      backgroundColor: c.surfaceAlt,
      color: c.text,
      paddingHorizontal: 12,
      paddingVertical: 10,
      fontSize: 14,
    },
    error: { color: c.danger, fontSize: 12, marginTop: 12 },
    button: { marginTop: 20, alignItems: 'center', borderRadius: 8, backgroundColor: c.accent, paddingVertical: 12 },
    buttonDisabled: { opacity: 0.4 },
    buttonText: { color: c.accentText, fontSize: 14, fontWeight: '600' },
    scanFrame: {
      position: 'absolute',
      left: '50%',
      marginLeft: -130,
      top: '30%',
      width: 260,
      height: 260,
      borderWidth: 2,
      borderColor: '#5eead4',
      borderRadius: 16,
    },
    scannerRoot: { flex: 1, backgroundColor: '#000' },
    scannerOverlay: {
      position: 'absolute',
      left: 0,
      right: 0,
      top: 0,
      paddingTop: 54,
      paddingHorizontal: 24,
      alignItems: 'center',
      gap: 10,
    },
    scannerTitle: { color: '#fff', fontSize: 18, fontWeight: '600', textAlign: 'center' },
    scannerHint: { color: '#d1fae5', fontSize: 13 },
    scannerError: { color: '#fecaca', fontSize: 13, textAlign: 'center' },
    scannerClose: {
      marginTop: 8,
      borderRadius: 8,
      backgroundColor: 'rgba(0,0,0,0.55)',
      borderWidth: 1,
      borderColor: 'rgba(255,255,255,0.25)',
      paddingHorizontal: 18,
      paddingVertical: 9,
    },
    scannerCloseText: { color: '#fff', fontSize: 14, fontWeight: '600' },
  })
