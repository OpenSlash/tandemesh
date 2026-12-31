import { useEffect, useState, type ReactNode } from 'react'
import { ScrollView, View } from 'react-native'
import { ChevronRight, Keyboard, Network, ScanLine } from 'lucide-react-native'
import { KeyboardSpace } from '../components/KeyboardSpace'
import { Screen } from '../components/Screen'
import { Button } from '../components/ui/button'
import { Icon } from '../components/ui/icon'
import { Text } from '../components/ui/text'
import { MetaText, Row, SectionHeader } from '../components/ui/row'
import { TailnetSetup } from '../components/TailnetSetup'
import { TextField } from '../components/ui/text-field'
import { useI18n } from '../lib/i18n'
import { usePairing } from '../lib/PairingContext'
import { openPrivacyPolicy } from '../lib/privacy'
import { useRouter } from '../lib/RouterContext'
import { tailnetAvailable } from '../lib/tailnet'
import { cn } from '../lib/utils'

// The pairing flow's pages. Their state is in lib/PairingContext; the stack around them
// (native on iOS and Android, navigation/useStack on HarmonyOS) draws their headers.

/** Scrolls above the keyboard, with the page's horizontal padding. */
function Page({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <KeyboardSpace className="flex-1">
      <ScrollView contentContainerClassName={cn('grow pb-8 pt-5', className)} keyboardShouldPersistTaps="handled">
        {children}
      </ScrollView>
    </KeyboardSpace>
  )
}

/** The first page: what pairing does, how to get a code, the scanner and the other ways. */
export function PairStartScreen() {
  const { t, lang } = useI18n()
  const router = useRouter()
  const { busy, error, scanError, fromLink, openScanner } = usePairing()

  // A pairing link that opened the app has filled the manual page; show it.
  useEffect(() => {
    if (fromLink) router.navigate('PairManual')
    // Once, on arrival.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const chevron = <Icon as={ChevronRight} size={18} className="text-dim" />
  return (
    <Screen>
      <Page className="justify-center">
        <View className="px-4">
          <Text className="text-muted text-sm font-semibold tracking-[2px] uppercase">Tandemesh</Text>
          <Text className="mt-2.5 text-fg text-[28px] font-bold">{t('pair.title')}</Text>
          <Text className="mt-2 text-muted text-base leading-[22px]">{t('pair.hint')}</Text>

          <View className="mt-7 gap-3.5">
            {[t('pair.step1'), t('pair.step2'), t('pair.step3')].map((text, index) => (
              <View key={text} className="flex-row items-start gap-3">
                <View className="items-center justify-center rounded-xl border border-line2 w-6 h-6">
                  <Text className="text-fg-soft text-sm font-bold">{index + 1}</Text>
                </View>
                <View className="flex-1 pt-[1px]">
                  <Text className="text-fg-soft text-base leading-[22px]">{text}</Text>
                  {/* An address to type on the computer, not a link: the page also offers the
                      Android app, and stores refuse apps that lead to downloads outside them. */}
                  {index === 0 ? <Text selectable className="mt-1 text-muted text-sm leading-[19px]">{t('pair.install')}</Text> : null}
                </View>
              </View>
            ))}
          </View>

          <Button
            variant="primary"
            loading={busy}
            onPress={openScanner}
            className="mt-7 h-12"
          >
            {busy ? null : <Icon as={ScanLine} size={18} />}
            <Text>{busy ? t('pair.pairing') : t('pair.scan')}</Text>
          </Button>
          {scanError ? <Text className="mt-2.5 text-err text-base leading-[18px]">{scanError}</Text> : null}
          {error && !busy ? <Text className="mt-2.5 text-err text-base leading-[18px]">{error}</Text> : null}
        </View>

        <View className="mt-7">
          <SectionHeader>{t('pair.otherWays')}</SectionHeader>
          <View className="border-t-hairline border-t-line">
            <Row
              leading={<Icon as={Keyboard} size={17} strokeWidth={1.8} className="text-fg-soft" />}
              title={t('pair.manual')}
              meta={<MetaText>{t('pair.manualHint')}</MetaText>}
              trailing={chevron}
              onPress={() => router.navigate('PairManual')}
            />
            {tailnetAvailable() ? (
              <Row
                leading={<Icon as={Network} size={17} strokeWidth={1.8} className="text-fg-soft" />}
                title={t('pair.tailnet')}
                meta={<MetaText>{t('pair.tailnetHint')}</MetaText>}
                trailing={chevron}
                onPress={() => router.navigate('PairTailnet')}
              />
            ) : null}
          </View>
        </View>

        <Text className="mt-5 text-dim text-base leading-[19px] px-4">{t('pair.network')}</Text>
        <Text accessibilityRole="link" onPress={() => openPrivacyPolicy(lang)} className="mt-1 self-start px-4 py-2 text-muted text-base underline">
          {t('privacy.policy')}
        </Text>
      </Page>
    </Screen>
  )
}

/** The address and code typed in, for when the camera cannot scan. */
export function PairManualScreen() {
  const { t } = useI18n()
  const { host, code, deviceName, busy, error, ready, setHost, setCode, setDeviceName, pair } = usePairing()
  return (
    <Page className="px-4">
      <TextField
        label={t('pair.host')}
        hint={t('pair.hostHint')}
        value={host}
        onChangeText={setHost}
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="url"
        placeholder="http://192.168.1.10:8080"
        containerClassName="mt-5"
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
        className="text-[22px] font-semibold tabular-nums tracking-[4px]"
        containerClassName="mt-5"
      />
      <TextField
        label={t('pair.device')}
        hint={t('pair.deviceHint')}
        value={deviceName}
        onChangeText={setDeviceName}
        returnKeyType="done"
        containerClassName="mt-5"
      />
      <Button
        variant="primary"
        loading={busy}
        disabled={!ready}
        onPress={pair}
        className="mt-7 h-12"
      >
        <Text>{busy ? t('pair.pairing') : t('pair.action')}</Text>
      </Button>
      {error && !busy ? <Text className="mt-2.5 text-err text-base leading-[18px]">{error}</Text> : null}
    </Page>
  )
}

/** Joins the tailnet first, for a plane only reachable there, then scans from here. */
export function PairTailnetScreen() {
  const { t } = useI18n()
  const { busy, scanError, openScanner } = usePairing()
  const [joined, setJoined] = useState(false)
  return (
    <Page className="px-4">
      <TailnetSetup className="mt-5" onRunning={setJoined} />
      <Text className="mt-5 text-dim text-base leading-[19px]">{t('pair.tailnetThen')}</Text>
      <Button
        // Turning the network on comes first.
        variant={joined ? 'primary' : 'secondary'}
        loading={busy}
        onPress={openScanner}
        className="mt-5 h-[46px]"
      >
        {busy ? null : <Icon as={ScanLine} size={18} />}
        <Text>{busy ? t('pair.pairing') : t('pair.scan')}</Text>
      </Button>
      {scanError ? <Text className="mt-2.5 text-err text-base leading-[18px]">{scanError}</Text> : null}
    </Page>
  )
}

// Rows and section headers run edge to edge with 16 pt insets (components/Row); the
// rest of the page lines up with them.
