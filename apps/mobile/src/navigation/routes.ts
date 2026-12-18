import type { NativeStackNavigationOptions } from '@react-navigation/native-stack'
import type { TranslationKey } from '../lib/i18n'
import type { ThemeColors } from '../lib/theme'
import { SECTION_TITLES, type SettingsSection } from '../screens/SettingsScreen'

// One place for what the top of a pushed page shows, read by the native stack
// (NativeApp) and by the HarmonyOS stack header (components/StackHeader), so both
// title the same page alike.

const TITLES: Record<string, TranslationKey> = {
  Terminal: 'terminal.title',
  TaskDetail: 'task.title',
  RunDetail: 'run.title',
  Diff: 'diff.title',
  SessionDetail: 'session.title',
  AgentSessions: 'agents.sessionsTitle',
  Group: 'groups.title',
  Notifications: 'notifications.title',
  Settings: 'settings.title',
  PairManual: 'pair.manual',
  PairTailnet: 'tailnet.title',
}

// Pages that draw their own top: the tab bar's home, the live conversation, the
// first pairing page.
const HEADERLESS = new Set(['Main', 'Conversation', 'PairStart'])

export function hasHeader(name: string): boolean {
  return !HEADERLESS.has(name)
}

export function routeTitle(
  name: string,
  params: Record<string, string> | undefined,
  t: (key: TranslationKey) => string,
): string {
  if (name === 'SettingsSection') return t(SECTION_TITLES[params?.section as SettingsSection] ?? 'settings.title')
  return TITLES[name] ? t(TITLES[name]) : ''
}

/** The native stack's options for a page, matching StackHeader on HarmonyOS. */
export function stackOptions(
  colors: ThemeColors,
  t: (key: TranslationKey) => string,
  route: { name: string; params?: object },
): NativeStackNavigationOptions {
  return {
    headerShown: hasHeader(route.name),
    title: routeTitle(route.name, route.params as Record<string, string> | undefined, t),
    headerStyle: { backgroundColor: colors.panel },
    headerTintColor: colors.fg,
    // The previous page is often the tab bar, whose route name ("Main") is no title.
    headerBackButtonDisplayMode: 'minimal',
    contentStyle: { backgroundColor: colors.bg },
  }
}
