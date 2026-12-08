import { useMemo, useRef, useState } from 'react'
import {
  Alert,
  Modal,
  PermissionsAndroid,
  Platform,
  Pressable,
  StyleSheet,
  Text,
  TextInput,
  TurboModuleRegistry,
  View,
} from 'react-native'
import type { TurboModule } from 'react-native'
import { Camera, CameraType } from 'react-native-camera-kit'
import { Screen } from '../components/Screen'
import { useI18n } from '../lib/i18n'
import { isNetworkError, userFacingError } from '../lib/errors'
import { useTheme, type ThemeColors } from '../lib/theme'
import { exchangePairing, parsePairingLink, type PairingHost } from '../lib/api'
import { withHost, type MobileSession } from '../lib/session'
import { Button } from '../components/Button'
import { TailnetCard } from '../components/TailnetCard'
import { prepareTailnet } from '../lib/tailnet'

interface Props {
  initialHost?: string
  initialCode?: string
  onPaired: (session: MobileSession) => void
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
      await prepareTailnet(candidates.map((entry) => entry.url))
      // Sequential on purpose: the code is single-use, so a parallel exchange would burn it.
      for (const candidate of candidates) {
        try {
          const result = await exchangePairing(candidate.url, codeValue, deviceName, Platform.OS)
          const hosts = candidates.map((entry) => entry.url)
          onPaired(withHost({ host: candidate.url, token: result.token, hosts }, candidate.url))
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
    if ((Platform.OS as string) === 'harmony') {
      // react-native-camera-kit has no HarmonyOS port; the system scanner stands in.
      const scanner = TurboModuleRegistry.get<{ scan(): Promise<string> } & TurboModule>('TandemeshScanner')
      try {
        const value = (await scanner?.scan()) ?? ''
        scanLock.current = false
        if (value) onReadCode({ codeStringValue: value })
      } catch (cause) {
        setScanError(cause instanceof Error && cause.message ? cause.message : t('pair.cameraFailed'))
      }
      return
    }
    if (Platform.OS === 'android') {
      const granted = await PermissionsAndroid.request(PermissionsAndroid.PERMISSIONS.CAMERA)
      if (granted !== PermissionsAndroid.RESULTS.GRANTED) {
        setScanError(t('pair.cameraDenied'))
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
      setScanError(t('pair.notPairingCode'))
      return
    }
    scanLock.current = true
    setScanLocked(true)
    // The address picked on the desktop goes first; the rest are fallbacks for other networks.
    const candidates = [{ url: parsed.host }, ...(parsed.hosts ?? []).filter((entry) => entry.url !== parsed.host)]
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
          <Text style={styles.title}>{t('pair.title')}</Text>
          <Text style={styles.hint}>
            {t('pair.hint')}
          </Text>

          <Button label={t('pair.scan')} onPress={() => void openScanner()} style={styles.scanButton} />
          {scanError && !scanning ? <Text style={styles.error}>{scanError}</Text> : null}

          <Text style={styles.label}>{t('pair.host')}</Text>
          <TextInput
            value={host}
            onChangeText={setHost}
            autoCapitalize="none"
            autoCorrect={false}
            placeholder="http://192.168.1.10:8080"
            placeholderTextColor={colors.faint}
            style={styles.input}
          />

          <Text style={styles.label}>{t('pair.code')}</Text>
          <TextInput
            value={code}
            onChangeText={setCode}
            autoCapitalize="characters"
            autoCorrect={false}
            placeholder="ABCD-EFGH"
            placeholderTextColor={colors.faint}
            style={styles.input}
          />

          <Text style={styles.label}>{t('pair.device')}</Text>
          <TextInput value={deviceName} onChangeText={setDeviceName} style={styles.input} />

          {error ? <Text style={styles.error}>{error}</Text> : null}

          <Button
            label={t('pair.action')}
            variant="primary"
            loading={busy}
            disabled={!host.trim() || !code.trim()}
            onPress={pair}
            style={styles.button}
          />
        </View>
        {/* A plane reached over Tailscale needs the node before pairing. */}
        <TailnetCard style={styles.tailnet} />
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
            onError={(event) => setScanError(event.nativeEvent.errorMessage || t('pair.cameraFailed'))}
          />
          <View pointerEvents="none" style={styles.scanFrame} />
          <View style={styles.scannerOverlay} pointerEvents="box-none">
            <Text style={styles.scannerTitle}>{t('pair.scanTitle')}</Text>
            {scanError ? <Text style={styles.scannerError}>{scanError}</Text> : null}
            {scanLocked ? <Text style={styles.scannerHint}>{t('pair.pairing')}</Text> : null}
            <Pressable
              style={styles.scannerClose}
              onPress={() => setScanning(false)}
              disabled={scanLocked}
            >
              <Text style={styles.scannerCloseText}>{t('common.cancel')}</Text>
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
    tailnet: { marginHorizontal: 0, marginTop: 12 },
    card: { borderRadius: 12, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 20 },
    brand: { color: c.muted, fontSize: 13, letterSpacing: 2, textTransform: 'uppercase' },
    title: { color: c.fg, fontSize: 26, fontWeight: '600', marginTop: 8 },
    hint: { color: c.muted, fontSize: 13, lineHeight: 19, marginTop: 8, marginBottom: 16 },
    scanButton: { marginBottom: 6 },
    label: { color: c.muted, fontSize: 11, textTransform: 'uppercase', letterSpacing: 1, marginTop: 10, marginBottom: 5 },
    input: {
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      color: c.fg,
      paddingHorizontal: 12,
      paddingVertical: 10,
      fontSize: 14,
    },
    error: { color: c.err, fontSize: 12, marginTop: 12 },
    button: { marginTop: 20 },
    scanFrame: {
      position: 'absolute',
      left: '50%',
      marginLeft: -130,
      top: '30%',
      width: 260,
      height: 260,
      borderWidth: 2,
      // Over the camera feed, so fixed light colours rather than theme tokens.
      borderColor: '#f5f5f5',
      borderRadius: 12,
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
    scannerHint: { color: '#e8e8e8', fontSize: 13 },
    scannerError: { color: '#eb5757', fontSize: 13, textAlign: 'center' },
    scannerClose: {
      marginTop: 8,
      borderRadius: 6,
      backgroundColor: 'rgba(0,0,0,0.55)',
      borderWidth: 1,
      borderColor: 'rgba(255,255,255,0.25)',
      paddingHorizontal: 18,
      paddingVertical: 9,
    },
    scannerCloseText: { color: '#fff', fontSize: 14, fontWeight: '600' },
  })
