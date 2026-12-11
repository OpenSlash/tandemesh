import { useMemo, useRef, useState, type ReactNode } from 'react'
import {
  Alert,
  KeyboardAvoidingView,
  Modal,
  PermissionsAndroid,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TurboModuleRegistry,
  View,
} from 'react-native'
import type { TurboModule } from 'react-native'
import { Camera, CameraType } from 'react-native-camera-kit'
import { ChevronLeft, ChevronRight, Keyboard, Network, ScanLine } from 'lucide-react-native'
import { Screen } from '../components/Screen'
import { useI18n } from '../lib/i18n'
import { isNetworkError, userFacingError } from '../lib/errors'
import { useTheme, type ThemeColors } from '../lib/theme'
import { exchangePairing, parsePairingLink, type PairingHost } from '../lib/api'
import { withHost, type MobileSession } from '../lib/session'
import { Button } from '../components/Button'
import { TailnetSetup } from '../components/TailnetSetup'
import { prepareTailnet, tailnetAvailable } from '../lib/tailnet'

interface Props {
  initialHost?: string
  initialCode?: string
  onPaired: (session: MobileSession) => void
}

// The start page leads with the scanner; typing the address and code, and joining a
// tailnet first, are pages of their own one tap away.
type Step = 'start' | 'manual' | 'tailnet'

// The plane shows codes as XXXX-XXXX (internal/api/mobile.go) and ignores the dash.
function formatCode(value: string) {
  const raw = value.toUpperCase().replace(/[^0-9A-Z]/g, '').slice(0, 8)
  return raw.length > 4 ? `${raw.slice(0, 4)}-${raw.slice(4)}` : raw
}

// What the plane lists the phone as until it is renamed there.
function defaultDeviceName() {
  if (Platform.OS === 'ios') return Platform.isPad ? 'iPad' : 'iPhone'
  return (Platform.OS as string) === 'harmony' ? 'HarmonyOS' : 'Android'
}

export function PairScreen({ initialHost, initialCode, onPaired }: Props) {
  // A pairing link opened from outside the app fills the manual page.
  const [step, setStep] = useState<Step>(initialHost || initialCode ? 'manual' : 'start')
  const [host, setHost] = useState(initialHost ?? '')
  const [code, setCode] = useState(formatCode(initialCode ?? ''))
  const [deviceName, setDeviceName] = useState(defaultDeviceName)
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

  const pair = () => void pairWithCandidates([{ url: host.trim().replace(/\/+$/, '') }], code)

  // A pasted pairing link fills both fields, with its other addresses as fallbacks.
  const onHostChange = (value: string) => {
    const parsed = parsePairingLink(value.trim())
    if (parsed.host && parsed.code) {
      setHost(parsed.host)
      setCode(formatCode(parsed.code))
      return
    }
    setHost(value)
  }
  const ready = host.trim().length > 0 && code.replace('-', '').length === 8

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
    setCode(formatCode(parsed.code))
    setScanning(false)
    void pairWithCandidates(candidates, parsed.code)
  }

  const start = (
    <>
      <Text style={styles.brand}>Tandemesh</Text>
      <Text style={styles.title}>{t('pair.title')}</Text>
      <Text style={styles.lead}>{t('pair.hint')}</Text>

      <View style={styles.steps}>
        {[t('pair.step1'), t('pair.step2'), t('pair.step3')].map((text, index) => (
          <View key={text} style={styles.stepRow}>
            <View style={styles.stepNumber}>
              <Text style={styles.stepNumberText}>{index + 1}</Text>
            </View>
            <Text style={styles.stepText}>{text}</Text>
          </View>
        ))}
      </View>

      <Button
        label={t('pair.scan')}
        variant="primary"
        icon={<ScanLine size={18} color={colors.actionFg} strokeWidth={2} />}
        loading={busy}
        onPress={() => void openScanner()}
        style={styles.primary}
      />
      {busy ? <Text style={styles.status}>{t('pair.pairing')}</Text> : null}
      {scanError && !scanning ? <Text style={styles.error}>{scanError}</Text> : null}
      {error && !busy ? <Text style={styles.error}>{error}</Text> : null}

      <Text style={styles.section}>{t('pair.otherWays')}</Text>
      <View style={styles.options}>
        <Option
          icon={<Keyboard size={20} color={colors.fgSoft} strokeWidth={1.8} />}
          title={t('pair.manual')}
          hint={t('pair.manualHint')}
          onPress={() => setStep('manual')}
          colors={colors}
        />
        {tailnetAvailable() ? (
          <Option
            icon={<Network size={20} color={colors.fgSoft} strokeWidth={1.8} />}
            title={t('pair.tailnet')}
            hint={t('pair.tailnetHint')}
            onPress={() => setStep('tailnet')}
            colors={colors}
          />
        ) : null}
      </View>

      <Text style={styles.footnote}>{t('pair.network')}</Text>
    </>
  )

  const manual = (
    <>
      <Text style={styles.pageTitle}>{t('pair.manual')}</Text>

      <Text style={styles.label}>{t('pair.host')}</Text>
      <TextInput
        value={host}
        onChangeText={onHostChange}
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="url"
        returnKeyType="next"
        placeholder="http://192.168.1.10:8080"
        placeholderTextColor={colors.faint}
        style={styles.input}
      />
      <Text style={styles.fieldHint}>{t('pair.hostHint')}</Text>

      <Text style={styles.label}>{t('pair.code')}</Text>
      <TextInput
        value={code}
        onChangeText={(value) => setCode(formatCode(value))}
        autoCapitalize="characters"
        autoCorrect={false}
        maxLength={9}
        placeholder="ABCD-EFGH"
        placeholderTextColor={colors.faint}
        style={[styles.input, styles.codeInput]}
      />
      <Text style={styles.fieldHint}>{t('pair.codeHint')}</Text>

      <Text style={styles.label}>{t('pair.device')}</Text>
      <TextInput value={deviceName} onChangeText={setDeviceName} style={styles.input} returnKeyType="done" />

      <Button
        label={busy ? t('pair.pairing') : t('pair.action')}
        variant="primary"
        loading={busy}
        disabled={!ready}
        onPress={pair}
        style={styles.primary}
      />
      {error && !busy ? <Text style={styles.error}>{error}</Text> : null}
    </>
  )

  const tailnet = (
    <>
      <Text style={styles.pageTitle}>{t('tailnet.title')}</Text>
      <TailnetSetup />
      <Text style={styles.footnote}>{t('pair.tailnetThen')}</Text>
      <Button label={t('pair.scan')} onPress={() => setStep('start')} style={styles.secondary} />
    </>
  )

  return (
    <Screen>
      {step !== 'start' ? (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={t('common.back')}
          hitSlop={8}
          style={styles.back}
          onPress={() => {
            setError('')
            setStep('start')
          }}
        >
          <ChevronLeft size={22} color={colors.fg} strokeWidth={2} />
          <Text style={styles.backText}>{t('common.back')}</Text>
        </Pressable>
      ) : null}
      <KeyboardAvoidingView style={styles.flex} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
        <ScrollView
          contentContainerStyle={[styles.content, step === 'start' && styles.centered]}
          keyboardShouldPersistTaps="handled"
        >
          {step === 'start' ? start : step === 'manual' ? manual : tailnet}
        </ScrollView>
      </KeyboardAvoidingView>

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

/** A row in the list of other ways to pair: icon, title and a line on when to use it. */
function Option({
  icon,
  title,
  hint,
  onPress,
  colors,
}: {
  icon: ReactNode
  title: string
  hint: string
  onPress: () => void
  colors: ThemeColors
}) {
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <Pressable
      accessibilityRole="button"
      style={({ pressed }) => [styles.option, pressed && styles.pressed]}
      onPress={onPress}
    >
      <View style={styles.optionIcon}>{icon}</View>
      <View style={styles.optionText}>
        <Text style={styles.optionTitle}>{title}</Text>
        <Text style={styles.optionHint}>{hint}</Text>
      </View>
      <ChevronRight size={18} color={colors.faint} />
    </Pressable>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    flex: { flex: 1 },
    content: { flexGrow: 1, paddingHorizontal: 24, paddingTop: 12, paddingBottom: 32 },
    centered: { justifyContent: 'center' },
    back: { flexDirection: 'row', alignItems: 'center', gap: 2, alignSelf: 'flex-start', paddingHorizontal: 14, paddingVertical: 10 },
    backText: { color: c.fg, fontSize: 16 },
    brand: { color: c.muted, fontSize: 12, fontWeight: '600', letterSpacing: 2, textTransform: 'uppercase' },
    title: { color: c.fg, fontSize: 28, fontWeight: '700', marginTop: 10 },
    lead: { color: c.muted, fontSize: 15, lineHeight: 22, marginTop: 8 },
    steps: { marginTop: 28, gap: 14 },
    stepRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 12 },
    stepNumber: {
      width: 24,
      height: 24,
      borderRadius: 12,
      borderWidth: 1,
      borderColor: c.line2,
      alignItems: 'center',
      justifyContent: 'center',
    },
    stepNumberText: { color: c.fgSoft, fontSize: 12, fontWeight: '700' },
    stepText: { flex: 1, color: c.fgSoft, fontSize: 15, lineHeight: 22, paddingTop: 1 },
    primary: { marginTop: 28, height: 48 },
    secondary: { marginTop: 20, height: 46 },
    status: { color: c.muted, fontSize: 13, marginTop: 10, textAlign: 'center' },
    error: { color: c.err, fontSize: 13, lineHeight: 18, marginTop: 10 },
    section: {
      color: c.muted,
      fontSize: 12,
      fontWeight: '600',
      letterSpacing: 0.6,
      textTransform: 'uppercase',
      marginTop: 36,
      marginBottom: 4,
    },
    options: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: c.line },
    option: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 14,
      paddingVertical: 14,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: c.line,
    },
    pressed: { opacity: 0.6 },
    optionIcon: { width: 24, alignItems: 'center' },
    optionText: { flex: 1, gap: 2 },
    optionTitle: { color: c.fg, fontSize: 16, fontWeight: '500' },
    optionHint: { color: c.muted, fontSize: 13, lineHeight: 18 },
    footnote: { color: c.faint, fontSize: 13, lineHeight: 19, marginTop: 24 },
    pageTitle: { color: c.fg, fontSize: 26, fontWeight: '700', marginBottom: 16 },
    label: { color: c.fgSoft, fontSize: 14, fontWeight: '600', marginTop: 18, marginBottom: 8 },
    fieldHint: { color: c.faint, fontSize: 12, lineHeight: 17, marginTop: 6 },
    input: {
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      color: c.fg,
      paddingHorizontal: 14,
      paddingVertical: 12,
      fontSize: 16,
    },
    codeInput: { fontSize: 22, letterSpacing: 4, fontWeight: '600', fontVariant: ['tabular-nums'] },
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
