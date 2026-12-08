import { useCallback, useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, Linking, StyleSheet, View } from 'react-native'
import { SafeAreaProvider } from 'react-native-safe-area-context'
import { NavigationContainer, DarkTheme, DefaultTheme } from '@react-navigation/native'
import { createNativeStackNavigator } from '@react-navigation/native-stack'
import { PairScreen } from './screens/PairScreen'
import { MainTabs } from './screens/MainTabs'
import { TaskDetailScreen } from './screens/TaskDetailScreen'
import { RunDetailScreen } from './screens/RunDetailScreen'
import { DiffScreen } from './screens/DiffScreen'
import { SessionDetailScreen } from './screens/SessionDetailScreen'
import { AgentSessionsScreen } from './screens/AgentSessionsScreen'
import { GroupScreen } from './screens/GroupScreen'
import { ConversationScreen } from './screens/ConversationScreen'
import { withNativeRouter } from './navigation/native-router'
import { parsePairingLink } from './lib/api'
import { ConnectionGate } from './components/ConnectionGate'
import { NotificationsScreen } from './screens/NotificationsScreen'
import { SECTION_TITLES, SettingsScreen, SettingsSectionScreen, type SettingsSection } from './screens/SettingsScreen'
import { BadgesProvider } from './lib/useBadges'
import { clearSession, loadSession, saveSession, type MobileSession } from './lib/session'
import type { RootStackParamList } from './navigation/types'
import { useTheme } from './lib/theme'
import { resumeTailnet } from './lib/tailnet'
import { useI18n } from './lib/i18n'

interface DeepLinkPair {
  host?: string
  code?: string
}

const Stack = createNativeStackNavigator<RootStackParamList>()

// Wrapped once: a new component type per render would remount the screen.
const TaskDetail = withNativeRouter(TaskDetailScreen)
const RunDetail = withNativeRouter(RunDetailScreen)
const Diff = withNativeRouter(DiffScreen)
const SessionDetail = withNativeRouter(SessionDetailScreen)
const AgentSessions = withNativeRouter(AgentSessionsScreen)
const Group = withNativeRouter(GroupScreen)
const Conversation = withNativeRouter(ConversationScreen)
const Notifications = withNativeRouter(NotificationsScreen)
const Settings = withNativeRouter(SettingsScreen)
const SettingsSectionPage = withNativeRouter(SettingsSectionScreen)

function App() {
  const { colors, isDark } = useTheme()
  const { t } = useI18n()
  const navigationTheme = useMemo(() => {
    const base = isDark ? DarkTheme : DefaultTheme
    return {
      ...base,
      colors: { ...base.colors, primary: colors.fg, background: colors.bg, card: colors.panel, text: colors.fg, border: colors.line },
    }
  }, [colors, isDark])
  const [pairLink, setPairLink] = useState<DeepLinkPair>({})
  const [paired, setPaired] = useState<MobileSession | null | undefined>(undefined)

  useEffect(() => {
    // The node comes up first so a plane on the tailnet answers the first probe.
    void resumeTailnet()
      .catch(() => undefined) // without the node the other addresses still work
      .then(loadSession)
      .then(setPaired)
  }, [])

  useEffect(() => {
    const apply = (url: string | null) => {
      if (!url) return
      const parsed = parsePairingLink(url)
      if (parsed.code || parsed.host) setPairLink(parsed)
    }
    void Linking.getInitialURL().then(apply)
    const subscription = Linking.addEventListener('url', (event) => apply(event.url))
    return () => subscription.remove()
  }, [])

  const signOut = useCallback(() => {
    void clearSession()
    setPaired(null)
  }, [])

  const updateSession = (next: MobileSession) => {
    void saveSession(next)
    setPaired(next)
  }

  if (paired === undefined) {
    return (
      <SafeAreaProvider>
      <View style={styles.root}>
        <View style={styles.loading}>
          <ActivityIndicator color={colors.muted} />
        </View>
      </View>
      </SafeAreaProvider>
    )
  }

  if (!paired) {
    return (
      <SafeAreaProvider>
      <View style={styles.root}>
        <PairScreen
          // Remount when a pairing link arrives while this screen is open.
          key={`${pairLink.host ?? ''}|${pairLink.code ?? ''}`}
          initialHost={pairLink.host}
          initialCode={pairLink.code}
          onPaired={async (next) => {
            await saveSession(next)
            setPaired(next)
          }}
        />
      </View>
      </SafeAreaProvider>
    )
  }

  return (
    <SafeAreaProvider>
    <ConnectionGate session={paired} onSessionChange={updateSession} onSignOut={signOut}>
      <BadgesProvider>
      <NavigationContainer theme={navigationTheme}>
        <Stack.Navigator
          screenOptions={{
            headerStyle: { backgroundColor: colors.panel },
            headerTintColor: colors.fg,
            // The previous screen is often the tab bar, whose route name ("Main") is not a title.
            headerBackButtonDisplayMode: 'minimal',
            contentStyle: { backgroundColor: colors.bg },
          }}
        >
          <Stack.Screen name="Main" component={MainTabs} options={{ headerShown: false }} />
          <Stack.Screen name="TaskDetail" component={TaskDetail} options={{ title: t('task.title') }} />
          <Stack.Screen name="RunDetail" component={RunDetail} options={{ title: t('run.title') }} />
          <Stack.Screen name="Diff" component={Diff} options={{ title: t('diff.title') }} />
          <Stack.Screen name="SessionDetail" component={SessionDetail} options={{ title: t('session.title') }} />
          <Stack.Screen name="AgentSessions" component={AgentSessions} options={{ title: t('agents.sessionsTitle') }} />
          <Stack.Screen name="Group" component={Group} options={{ title: t('groups.title') }} />
          <Stack.Screen name="Conversation" component={Conversation} options={{ headerShown: false }} />
          <Stack.Screen name="Notifications" component={Notifications} options={{ title: t('notifications.title') }} />
          <Stack.Screen name="Settings" component={Settings} options={{ title: t('settings.title') }} />
          <Stack.Screen
            name="SettingsSection"
            component={SettingsSectionPage}
            options={({ route }) => ({ title: t(SECTION_TITLES[route.params.section as SettingsSection] ?? 'settings.title') })}
          />
        </Stack.Navigator>
      </NavigationContainer>
      </BadgesProvider>
    </ConnectionGate>
    </SafeAreaProvider>
  )
}

const styles = StyleSheet.create({
  root: { flex: 1 },
  loading: { flex: 1, alignItems: 'center', justifyContent: 'center' },
})

export default App
