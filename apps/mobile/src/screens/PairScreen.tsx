import { useEffect, useMemo, type ReactNode } from 'react'
import { ScrollView, StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native'
import { ChevronRight, Keyboard, Network, ScanLine } from 'lucide-react-native'
import { KeyboardSpace } from '../components/KeyboardSpace'
import { Screen } from '../components/Screen'
import { Button } from '../components/ui/button'
import { Icon } from '../components/ui/icon'
import { Text } from '../components/ui/text'
import { MetaText, Row, SectionHeader } from '../components/Row'
import { TailnetSetup } from '../components/TailnetSetup'
import { TextField } from '../components/TextField'
import { useI18n } from '../lib/i18n'
import { usePairing } from '../lib/PairingContext'
import { useRouter } from '../lib/RouterContext'
import { tailnetAvailable } from '../lib/tailnet'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'

// The pairing flow's pages. Their state is in lib/PairingContext; the stack around them
// (native on iOS and Android, navigation/useStack on HarmonyOS) draws their headers.

/** Scrolls above the keyboard, with the page's horizontal padding. */
function Page({ children, style }: { children: ReactNode; style?: StyleProp<ViewStyle> }) {
  return (
    <KeyboardSpace style={layout.flex}>
      <ScrollView contentContainerStyle={[layout.content, style]} keyboardShouldPersistTaps="handled">
        {children}
      </ScrollView>
    </KeyboardSpace>
  )
}

/** The first page: what pairing does, how to get a code, the scanner and the other ways. */
export function PairStartScreen() {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const router = useRouter()
  const { busy, error, scanError, fromLink, openScanner } = usePairing()

  // A pairing link that opened the app has filled the manual page; show it.
  useEffect(() => {
    if (fromLink) router.navigate('PairManual')
    // Once, on arrival.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const chevron = <ChevronRight size={18} color={colors.faint} />
  return (
    <Screen>
      <Page style={layout.centered}>
        <View style={layout.inset}>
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
            variant="primary"
            loading={busy}
            onPress={openScanner}
            style={styles.primary}
          >
            {busy ? null : <Icon as={ScanLine} size={18} />}
            <Text>{busy ? t('pair.pairing') : t('pair.scan')}</Text>
          </Button>
          {scanError ? <Text style={styles.error}>{scanError}</Text> : null}
          {error && !busy ? <Text style={styles.error}>{error}</Text> : null}
        </View>

        <View style={styles.options}>
          <SectionHeader>{t('pair.otherWays')}</SectionHeader>
          <View style={styles.rows}>
            <Row
              leading={<Keyboard size={17} color={colors.fgSoft} strokeWidth={1.8} />}
              title={t('pair.manual')}
              meta={<MetaText>{t('pair.manualHint')}</MetaText>}
              trailing={chevron}
              onPress={() => router.navigate('PairManual')}
            />
            {tailnetAvailable() ? (
              <Row
                leading={<Network size={17} color={colors.fgSoft} strokeWidth={1.8} />}
                title={t('pair.tailnet')}
                meta={<MetaText>{t('pair.tailnetHint')}</MetaText>}
                trailing={chevron}
                onPress={() => router.navigate('PairTailnet')}
              />
            ) : null}
          </View>
        </View>

        <Text style={[styles.footnote, layout.inset]}>{t('pair.network')}</Text>
      </Page>
    </Screen>
  )
}

/** The address and code typed in, for when the camera cannot scan. */
export function PairManualScreen() {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const { host, code, deviceName, busy, error, ready, setHost, setCode, setDeviceName, pair } = usePairing()
  return (
    <Page style={layout.inset}>
      <TextField
        label={t('pair.host')}
        hint={t('pair.hostHint')}
        value={host}
        onChangeText={setHost}
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="url"
        placeholder="http://192.168.1.10:8080"
        style={styles.field}
      />
      <TextField
        label={t('pair.code')}
        hint={t('pair.codeHint')}
        value={code}
        onChangeText={setCode}
        autoCapitalize="characters"
        autoCorrect={false}
        maxLength={9}
        placeholder="ABCD-EFGH"
        inputStyle={styles.codeInput}
        style={styles.field}
      />
      <TextField
        label={t('pair.device')}
        hint={t('pair.deviceHint')}
        value={deviceName}
        onChangeText={setDeviceName}
        returnKeyType="done"
        style={styles.field}
      />
      <Button
        variant="primary"
        loading={busy}
        disabled={!ready}
        onPress={pair}
        style={styles.primary}
      >
        <Text>{busy ? t('pair.pairing') : t('pair.action')}</Text>
      </Button>
      {error && !busy ? <Text style={styles.error}>{error}</Text> : null}
    </Page>
  )
}

/** Joins the tailnet first, for a plane only reachable there, then scans from here. */
export function PairTailnetScreen() {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const { busy, scanError, openScanner } = usePairing()
  return (
    <Page style={layout.inset}>
      <TailnetSetup style={styles.field} />
      <Text style={styles.footnote}>{t('pair.tailnetThen')}</Text>
      <Button
        loading={busy}
        onPress={openScanner}
        style={styles.secondary}
      >
        {busy ? null : <Icon as={ScanLine} size={18} />}
        <Text>{busy ? t('pair.pairing') : t('pair.scan')}</Text>
      </Button>
      {scanError ? <Text style={styles.error}>{scanError}</Text> : null}
    </Page>
  )
}

// Rows and section headers run edge to edge with 16 pt insets (components/Row); the
// rest of the page lines up with them.
const layout = StyleSheet.create({
  flex: { flex: 1 },
  content: { flexGrow: 1, paddingTop: 20, paddingBottom: 32 },
  centered: { justifyContent: 'center' },
  inset: { paddingHorizontal: 16 },
})

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    brand: { color: c.muted, fontSize: font.sm, fontWeight: '600', letterSpacing: 2, textTransform: 'uppercase' },
    title: { color: c.fg, fontSize: 28, fontWeight: '700', marginTop: 10 },
    lead: { color: c.muted, fontSize: font.base, lineHeight: 22, marginTop: 8 },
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
    stepNumberText: { color: c.fgSoft, fontSize: font.sm, fontWeight: '700' },
    stepText: { flex: 1, color: c.fgSoft, fontSize: font.base, lineHeight: 22, paddingTop: 1 },
    primary: { marginTop: 28, height: 48 },
    secondary: { marginTop: 20, height: 46 },
    error: { color: c.err, fontSize: font.base, lineHeight: 18, marginTop: 10 },
    options: { marginTop: 28 },
    rows: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: c.line },
    footnote: { color: c.faint, fontSize: font.base, lineHeight: 19, marginTop: 20 },
    field: { marginTop: 20 },
    codeInput: { fontSize: 22, letterSpacing: 4, fontWeight: '600', fontVariant: ['tabular-nums'] },
  })
