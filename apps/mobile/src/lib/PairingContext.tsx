import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { Alert, PermissionsAndroid, Platform, Pressable, StyleSheet, Text, TurboModuleRegistry, View } from 'react-native'
import { Modal } from '../components/Modal'
import { PairingCamera } from '../components/PairingCamera'
import type { TurboModule } from 'react-native'
import { exchangePairing, parsePairingLink, type PairingHost } from './api'
import { defaultDeviceName } from './device'
import { isNetworkError, userFacingError } from './errors'
import { useI18n } from './i18n'
import { withHost, type MobileSession } from './session'
import { font } from './font'
import { prepareTailnet } from './tailnet'

// The pairing flow's state, shared by its pages (screens/PairScreen.tsx): the fields of
// the manual page, the exchange with the plane and the camera scanner, which any page
// can open.

export interface PairingValue {
  host: string
  code: string
  deviceName: string
  busy: boolean
  error: string
  scanError: string
  // A pairing link opened the app: the manual page should show it.
  fromLink: boolean
  ready: boolean
  setHost: (value: string) => void
  setCode: (value: string) => void
  setDeviceName: (value: string) => void
  pair: () => void
  openScanner: () => void
}

const PairingContext = createContext<PairingValue | null>(null)

export function usePairing(): PairingValue {
  const value = useContext(PairingContext)
  if (!value) throw new Error('PairingContext is missing')
  return value
}

// The plane shows codes as XXXX-XXXX (internal/api/mobile.go) and ignores the dash.
export function formatCode(value: string) {
  const raw = value.toUpperCase().replace(/[^0-9A-Z]/g, '').slice(0, 8)
  return raw.length > 4 ? `${raw.slice(0, 4)}-${raw.slice(4)}` : raw
}

interface Props {
  initialHost?: string
  initialCode?: string
  onPaired: (session: MobileSession) => void | Promise<void>
  children: ReactNode
}

export function PairingProvider({ initialHost, initialCode, onPaired, children }: Props) {
  const [host, setHostValue] = useState(initialHost ?? '')
  const [code, setCodeValue] = useState(formatCode(initialCode ?? ''))
  const [deviceName, setDeviceNameValue] = useState('')
  // The default arrives from native code; it must not replace a name the user typed.
  const nameEdited = useRef(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [scanning, setScanning] = useState(false)
  const [scanError, setScanError] = useState('')
  const [scanLocked, setScanLocked] = useState(false)
  const scanLock = useRef(false)
  const { t } = useI18n()

  useEffect(() => {
    void defaultDeviceName().then((name) => {
      if (!nameEdited.current) setDeviceNameValue(name)
    })
  }, [])

  const pairWithCandidates = async (candidates: PairingHost[], codeValue: string) => {
    setBusy(true)
    setError('')
    let lastError: unknown = null
    try {
      await prepareTailnet(candidates.map((entry) => entry.url))
      const name = deviceName.trim() || (await defaultDeviceName())
      // Sequential on purpose: the code is single-use, so a parallel exchange would burn it.
      for (const candidate of candidates) {
        let token: string
        try {
          token = (await exchangePairing(candidate.url, codeValue, name, Platform.OS)).token
        } catch (nextError) {
          lastError = nextError
          continue
        }
        const hosts = candidates.map((entry) => entry.url)
        try {
          await onPaired(withHost({ host: candidate.url, token, hosts }, candidate.url))
        } catch {
          // The code is spent, so another address cannot help.
          setError(t('pair.saveFailed'))
          Alert.alert(t('live.errorTitle'), t('pair.saveFailed'))
        }
        return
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

  const pair = () => void pairWithCandidates([{ url: host.trim().replace(/\/+$/, '') }], code)

  // A pasted pairing link fills both fields.
  const setHost = (value: string) => {
    const parsed = parsePairingLink(value.trim())
    if (parsed.host && parsed.code) {
      setHostValue(parsed.host)
      setCodeValue(formatCode(parsed.code))
      return
    }
    setHostValue(value)
  }
  const ready = host.trim().length > 0 && code.replace('-', '').length === 8

  const openScanner = async () => {
    setScanError('')
    if (Platform.OS === 'android') {
      const granted = await PermissionsAndroid.request(PermissionsAndroid.PERMISSIONS.CAMERA)
      if (granted !== PermissionsAndroid.RESULTS.GRANTED) {
        setScanError(t('pair.cameraDenied'))
        return
      }
    }
    if (Platform.OS !== 'ios') {
      // react-native-camera-kit serves iOS only: it has no HarmonyOS port, and on Android it
      // reports usage to Google. HarmonyOS has a system scanner that takes no prompt.
      const scanner = TurboModuleRegistry.get<{ scan(prompt?: string): Promise<string> } & TurboModule>('TandemeshScanner')
      try {
        const value = (await (Platform.OS === 'android' ? scanner?.scan(t('pair.scanTitle')) : scanner?.scan())) ?? ''
        scanLock.current = false
        if (value) onReadCode({ codeStringValue: value })
      } catch (cause) {
        setScanError(cause instanceof Error && cause.message ? cause.message : t('pair.cameraFailed'))
      }
      return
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
    setHostValue(candidates[0].url)
    setCodeValue(formatCode(parsed.code))
    setScanning(false)
    void pairWithCandidates(candidates, parsed.code)
  }

  const value: PairingValue = {
    host,
    code,
    deviceName,
    busy,
    error,
    scanError: scanning ? '' : scanError,
    fromLink: Boolean(initialHost || initialCode),
    ready,
    setHost,
    setCode: (next) => setCodeValue(formatCode(next)),
    setDeviceName: (next) => {
      nameEdited.current = true
      setDeviceNameValue(next)
    },
    pair,
    openScanner: () => void openScanner(),
  }

  return (
    <PairingContext.Provider value={value}>
      {children}
      <Modal visible={scanning} animationType="slide" onRequestClose={() => setScanning(false)}>
        <View style={styles.scannerRoot}>
          <PairingCamera onReadCode={onReadCode} onError={(message) => setScanError(message || t('pair.cameraFailed'))} />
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
    </PairingContext.Provider>
  )
}

// Over the camera feed, so fixed colours rather than theme tokens.
const styles = StyleSheet.create({
    scanFrame: {
      position: 'absolute',
      left: '50%',
      marginLeft: -130,
      top: '30%',
      width: 260,
      height: 260,
      borderWidth: 2,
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
    scannerTitle: { color: '#fff', fontSize: font.xl, fontWeight: '600', textAlign: 'center' },
    scannerHint: { color: '#e8e8e8', fontSize: font.base },
    scannerError: { color: '#eb5757', fontSize: font.base, textAlign: 'center' },
    scannerClose: {
      marginTop: 8,
      borderRadius: 6,
      backgroundColor: 'rgba(0,0,0,0.55)',
      borderWidth: 1,
      borderColor: 'rgba(255,255,255,0.25)',
      paddingHorizontal: 18,
      paddingVertical: 9,
    },
    scannerCloseText: { color: '#fff', fontSize: font.base, fontWeight: '600' },
})
