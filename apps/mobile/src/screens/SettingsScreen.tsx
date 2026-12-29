import { useEffect, useState, type ReactNode } from 'react'
import { Alert, Platform, Pressable, ScrollView, Text, View } from 'react-native'
import { Check, ChevronRight, Cpu, Gauge, Globe, Info, Languages, LayoutGrid, LogOut, Moon, Network, ShieldCheck, Sun, type LucideIcon } from 'lucide-react-native'
import { KeyboardSpace } from '../components/KeyboardSpace'
import { Icon } from '../components/ui/icon'
import { awakeModes, useAwakeSettings } from '../lib/KeepAwake'
import { useConnection } from '../components/ConnectionGate'
import { HostList } from '../components/HostList'
import { MachineList, UsageView } from '../components/PlaneOverview'
import { SectionHeader } from '../components/ui/row'
import { TailnetSetup } from '../components/TailnetSetup'
import { LANGUAGES, useI18n, type Lang, type TranslationKey } from '../lib/i18n'
import { openPrivacyPolicy } from '../lib/privacy'
import { useRouter } from '../lib/RouterContext'
import { useSession } from '../lib/SessionContext'
import { tailnetAvailable, tailnetStatus, type TailnetStatus } from '../lib/tailnet'
import { useTheme, type ThemeMode } from '../lib/theme'
import { useWorkspace } from '../lib/WorkspaceContext'
import { cn } from '../lib/utils'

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
  const { mode } = useTheme()
  const awake = useAwakeSettings()
  const router = useRouter()
  const [tailnet, setTailnet] = useState<TailnetStatus | null>(null)

  useEffect(() => {
    if (tailnetAvailable()) void tailnetStatus().then(setTailnet)
  }, [])

  const open = (section: SettingsSection) => router.navigate('SettingsSection', { section })
  const icon = (as: LucideIcon) => <Icon as={as} size={17} strokeWidth={1.8} className="text-fg-soft" />

  const confirmSignOut = () => {
    Alert.alert(t('settings.unpairTitle'), t('settings.unpairBody'), [
      { text: t('common.cancel'), style: 'cancel' },
      { text: t('settings.unpairAction'), style: 'destructive', onPress: onSignOut },
    ])
  }

  return (
    <ScrollView className="flex-1 bg-bg" contentContainerClassName="pb-10">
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
      <MenuRow icon={icon(ShieldCheck)} label={t('privacy.policy')} onPress={() => openPrivacyPolicy(lang)} />

      <View className="h-6" />
      <MenuRow icon={<Icon as={LogOut} size={17} strokeWidth={1.8} className="text-err" />} label={t('settings.unpair')} danger onPress={confirmSignOut} />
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
  const { mode, setMode } = useTheme()
  const awake = useAwakeSettings()

  let body: ReactNode = null
  if (section === 'addresses') body = <View className="p-4"><HostList hosts={hosts} current={host} onPick={switchHost} /></View>
  if (section === 'tailnet') body = <TailnetSetup className="mx-4 mt-4" />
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
    <KeyboardSpace className="flex-1 bg-bg" iosAdjusts>
      <ScrollView className="flex-1" contentContainerClassName="pb-10" keyboardShouldPersistTaps="handled" automaticallyAdjustKeyboardInsets>
        {body}
      </ScrollView>
    </KeyboardSpace>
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
  // Rows that open a page show a chevron; rows that pick a value show a check.
  const opensPage = onPress && checked === undefined && !danger
  return (
    <Pressable disabled={!onPress} onPress={onPress} className="flex-row items-center px-4 gap-3 min-h-12 border-b-hairline border-b-line bg-bg active:bg-panel2">
      {icon ? <View className="items-center w-5">{icon}</View> : null}
      <Text className={cn('flex-1 text-fg text-base', danger && 'text-err')} numberOfLines={1}>{label}</Text>
      {value ? <Text className="shrink max-w-[50%] text-muted text-base" numberOfLines={1}>{value}</Text> : null}
      {checked ? <Icon as={Check} size={17} className="text-fg" /> : null}
      {opensPage ? <Icon as={ChevronRight} size={16} className="text-dim" /> : null}
    </Pressable>
  )
}
