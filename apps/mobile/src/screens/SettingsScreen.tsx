import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { Alert, Platform, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native'
import { Check, ChevronRight, Cpu, Gauge, Globe, Info, Languages, LayoutGrid, LogOut, Moon, Network, Sun } from 'lucide-react-native'
import { awakeModes, useAwakeSettings } from '../lib/KeepAwake'
import { useConnection } from '../components/ConnectionGate'
import { HostList } from '../components/HostList'
import { MachineList, UsageView } from '../components/PlaneOverview'
import { SectionHeader } from '../components/ui/row'
import { TailnetSetup } from '../components/TailnetSetup'
import { LANGUAGES, useI18n, type Lang, type TranslationKey } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useSession } from '../lib/SessionContext'
import { tailnetAvailable, tailnetStatus, type TailnetStatus } from '../lib/tailnet'
import { font } from '../lib/font'
import { useTheme, type ThemeColors, type ThemeMode } from '../lib/theme'
import { useWorkspace } from '../lib/WorkspaceContext'

const APP_VERSION = '0.1.0'

export type SettingsSection = 'addresses' | 'tailnet' | 'workspace' | 'machines' | 'usage' | 'language' | 'theme' | 'awake'

/** The page title of each section, for the stack header. */
export const SECTION_TITLES: Record<SettingsSection, TranslationKey> = {
  addresses: 'connect.addresses',
  tailnet: 'tailnet.title',
  workspace: 'settings.workspace',
  machines: 'settings.machines',
  usage: 'settings.usage',
  language: 'settings.language',
  theme: 'settings.theme',
  awake: 'settings.awake',
}

const LANGS = Object.entries(LANGUAGES).map(([code, { name }]) => [code, name]) as [Lang, string][]

/**
 * Settings are rare, so they sit behind the gear in the top bar: a grouped menu whose
 * entries open their own page, rather than every control on one long page.
 */
export function SettingsScreen() {
  const { onSignOut } = useSession()
  const { host } = useConnection()
  const { workspace } = useWorkspace()
  const { t, lang } = useI18n()
  const { colors, mode } = useTheme()
  const awake = useAwakeSettings()
  const router = useRouter()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [tailnet, setTailnet] = useState<TailnetStatus | null>(null)

  useEffect(() => {
    if (tailnetAvailable()) void tailnetStatus().then(setTailnet)
  }, [])

  const open = (section: SettingsSection) => router.navigate('SettingsSection', { section })
  const icon = (Icon: typeof Globe) => <Icon size={17} color={colors.fgSoft} strokeWidth={1.8} />

  const confirmSignOut = () => {
    Alert.alert(t('settings.unpairTitle'), t('settings.unpairBody'), [
      { text: t('common.cancel'), style: 'cancel' },
      { text: t('settings.unpairAction'), style: 'destructive', onPress: onSignOut },
    ])
  }

  return (
    <ScrollView style={styles.screen} contentContainerStyle={styles.content}>
      <SectionHeader>{t('settings.group.connection')}</SectionHeader>
      <MenuRow icon={icon(Globe)} label={t('connect.addresses')} value={host.replace(/^https?:\/\//, '')} onPress={() => open('addresses')} />
      {tailnetAvailable() ? (
        <MenuRow
          icon={icon(Network)}
          label={t('tailnet.title')}
          value={tailnet?.state === 'running' ? t('tailnet.running') : tailnet?.state === 'off' ? t('settings.off') : undefined}
          onPress={() => open('tailnet')}
        />
      ) : null}

      <SectionHeader>{t('settings.group.workspace')}</SectionHeader>
      <MenuRow icon={icon(LayoutGrid)} label={t('settings.workspace')} value={workspace.name} onPress={() => open('workspace')} />
      <MenuRow icon={icon(Cpu)} label={t('settings.machines')} onPress={() => open('machines')} />
      <MenuRow icon={icon(Gauge)} label={t('settings.usage')} onPress={() => open('usage')} />

      <SectionHeader>{t('settings.group.appearance')}</SectionHeader>
      <MenuRow icon={icon(Languages)} label={t('settings.language')} value={LANGS.find(([key]) => key === lang)?.[1]} onPress={() => open('language')} />
      <MenuRow icon={icon(Sun)} label={t('settings.awake')} value={t(`settings.awake.${awake.mode}`)} onPress={() => open('awake')} />
      <MenuRow icon={icon(Moon)} label={t('settings.theme')} value={t(`settings.theme.${mode}` as TranslationKey)} onPress={() => open('theme')} />

      <SectionHeader>{t('settings.group.about')}</SectionHeader>
      <MenuRow icon={icon(Info)} label={t('settings.version')} value={`${APP_VERSION} · ${Platform.OS}`} />

      <View style={styles.gap} />
      <MenuRow icon={<LogOut size={17} color={colors.err} strokeWidth={1.8} />} label={t('settings.unpair')} danger onPress={confirmSignOut} />
    </ScrollView>
  )
}

/** One settings page, opened from the menu. */
export function SettingsSectionScreen() {
  const { params } = useRouter()
  const section = (params?.section ?? 'addresses') as SettingsSection
  const { host, hosts, switchHost } = useConnection()
  const { workspace, workspaces, selectWorkspace } = useWorkspace()
  const { lang, setLang, t } = useI18n()
  const awake = useAwakeSettings()
  const { colors, mode, setMode } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])

  let body: ReactNode = null
  if (section === 'addresses') body = <View style={styles.padded}><HostList hosts={hosts} current={host} onPick={switchHost} /></View>
  if (section === 'tailnet') body = <TailnetSetup style={styles.tailnet} />
  if (section === 'machines') body = <MachineList />
  if (section === 'usage') body = <UsageView />
  if (section === 'workspace') {
    body = workspaces.map((item) => (
      <MenuRow key={item.id} label={item.name} checked={item.id === workspace.id} onPress={() => selectWorkspace(item.id)} />
    ))
  }
  if (section === 'language') {
    body = LANGS.map(([key, label]) => <MenuRow key={key} label={label} checked={lang === key} onPress={() => setLang(key)} />)
  }
  if (section === 'awake') {
    body = awakeModes.map(key => (
      <MenuRow key={key} label={t(`settings.awake.${key}`)} checked={awake.mode === key} onPress={() => awake.select(key)} />
    ))
  }
  if (section === 'theme') {
    body = (['system', 'light', 'dark'] as ThemeMode[]).map((key) => (
      <MenuRow key={key} label={t(`settings.theme.${key}` as TranslationKey)} checked={mode === key} onPress={() => setMode(key)} />
    ))
  }
  return (
    <ScrollView style={styles.screen} contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled" automaticallyAdjustKeyboardInsets>
      {body}
    </ScrollView>
  )
}

interface MenuRowProps {
  label: string
  icon?: ReactNode
  value?: string
  checked?: boolean
  danger?: boolean
  onPress?: () => void
}

function MenuRow({ label, icon, value, checked, danger, onPress }: MenuRowProps) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  // Rows that open a page show a chevron; rows that pick a value show a check.
  const opensPage = onPress && checked === undefined && !danger
  return (
    <Pressable disabled={!onPress} onPress={onPress} style={({ pressed }) => [styles.row, pressed && styles.pressed]}>
      {icon ? <View style={styles.icon}>{icon}</View> : null}
      <Text style={[styles.label, danger && styles.danger]} numberOfLines={1}>{label}</Text>
      {value ? <Text style={styles.value} numberOfLines={1}>{value}</Text> : null}
      {checked ? <Check size={17} color={colors.fg} /> : null}
      {opensPage ? <ChevronRight size={16} color={colors.faint} /> : null}
    </Pressable>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    screen: { flex: 1, backgroundColor: c.bg },
    content: { paddingBottom: 40 },
    padded: { padding: 16 },
    tailnet: { marginHorizontal: 16, marginTop: 16 },
    gap: { height: 24 },
    row: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 12,
      minHeight: 48,
      paddingHorizontal: 16,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: c.line,
      backgroundColor: c.bg,
    },
    pressed: { backgroundColor: c.panel2 },
    icon: { width: 20, alignItems: 'center' },
    label: { flex: 1, color: c.fg, fontSize: font.base },
    danger: { color: c.err },
    value: { flexShrink: 1, maxWidth: '50%', color: c.muted, fontSize: font.base },
  })
