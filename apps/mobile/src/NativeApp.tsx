import { useCallback, useEffect, useLayoutEffect, useMemo, useState } from 'react'
import { ActivityIndicator, Linking, Platform, StyleSheet, View } from 'react-native'
import { SafeAreaProvider } from 'react-native-safe-area-context'
import { NavigationContainer, DarkTheme, DefaultTheme, useIsFocused, useNavigation } from '@react-navigation/native'
import { createNativeStackNavigator, type NativeStackNavigationProp } from '@react-navigation/native-stack'
import { PairManualScreen, PairStartScreen, PairTailnetScreen } from './screens/PairScreen'
import { PairingProvider } from './lib/PairingContext'
import { stackOptions } from './navigation/routes'
import { MainTabs } from './screens/MainTabs'
import { TaskDetailScreen } from './screens/TaskDetailScreen'
import { RunDetailScreen } from './screens/RunDetailScreen'
import { DiffScreen } from './screens/DiffScreen'
import { SessionDetailScreen } from './screens/SessionDetailScreen'
import { AgentSessionsScreen } from './screens/AgentSessionsScreen'
import { GroupScreen } from './screens/GroupScreen'
import { useTopInset } from './components/Screen'
import { useTerminalHeader } from './navigation/useTerminalHeader'
import { TerminalScreen } from './screens/TerminalScreen'
import { TerminalHeader, type TerminalHeaderState } from './lib/TerminalHeader'
import { TerminalHeaderActions } from './components/TerminalHeaderActions'
import { terminalHeaderItems } from './navigation/terminalHeaderItems'
import { ConversationScreen } from './screens/ConversationScreen'
import { withNativeRouter } from './navigation/native-router'
import { parsePairingLink } from './lib/api'
import { ConnectionGate } from './components/ConnectionGate'
import { NotificationsScreen } from './screens/NotificationsScreen'
import { SettingsScreen, SettingsSectionScreen } from './screens/SettingsScreen'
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
// Diff lines are long and scroll sideways; they use all the width there is.
const Diff = withNativeRouter(DiffScreen, { full: true })
const SessionDetail = withNativeRouter(SessionDetailScreen)
const AgentSessions = withNativeRouter(AgentSessionsScreen)
const Group = withNativeRouter(GroupScreen)
const Terminal = withNativeRouter(function NativeTerminal() {
  const focused = useIsFocused()
  const hidden = useTerminalHeader(focused)
  const top = useTopInset()
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList, 'Terminal'>>()
  // The terminal's controls sit in the header, level with the back button: native bar items on iOS.
  const [header, setHeader] = useState<TerminalHeaderState | null>(null)
  useLayoutEffect(() => {
    if (Platform.OS === 'ios') navigation.setOptions({ unstable_headerRightItems: header ? () => terminalHeaderItems(header) : undefined })
    else navigation.setOptions({ headerRight: header ? () => <TerminalHeaderActions header={header} /> : undefined })
  }, [navigation, header])
  return (
    <TerminalHeader.Provider value={setHeader}>
      <View style={{ flex: 1, paddingTop: hidden ? top : 0 }}>
        <TerminalScreen focused={focused} />
      </View>
    </TerminalHeader.Provider>
  )
}, { full: true })
const Conversation = withNativeRouter(ConversationScreen)
const Notifications = withNativeRouter(NotificationsScreen)
const Settings = withNativeRouter(SettingsScreen)
const SettingsSectionPage = withNativeRouter(SettingsSectionScreen)
const PairStart = withNativeRouter(PairStartScreen)
const PairManual = withNativeRouter(PairManualScreen)
const PairTailnet = withNativeRouter(PairTailnetScreen)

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

  // Both stacks title and style their pages from navigation/routes.
  const screenOptions = ({ route }: { route: { name: string; params?: object } }) => stackOptions(colors, t, route)

  if (!paired) {
    return (
      <SafeAreaProvider>
      <NavigationContainer theme={navigationTheme}>
        <PairingProvider
          // Start over when a pairing link arrives while pairing.
          key={`${pairLink.host ?? ''}|${pairLink.code ?? ''}`}
          initialHost={pairLink.host}
          initialCode={pairLink.code}
          onPaired={async (next) => {
            await saveSession(next)
            setPaired(next)
          }}
        >
          <Stack.Navigator screenOptions={screenOptions}>
            <Stack.Screen name="PairStart" component={PairStart} />
            <Stack.Screen name="PairManual" component={PairManual} />
            <Stack.Screen name="PairTailnet" component={PairTailnet} />
          </Stack.Navigator>
        </PairingProvider>
      </NavigationContainer>
      </SafeAreaProvider>
    )
  }

  return (
    <SafeAreaProvider>
    <ConnectionGate session={paired} onSessionChange={updateSession} onSignOut={signOut}>
      <BadgesProvider>
      <NavigationContainer theme={navigationTheme}>
        <Stack.Navigator screenOptions={screenOptions}>
          <Stack.Screen name="Main" component={MainTabs} />
          <Stack.Screen name="TaskDetail" component={TaskDetail} />
          <Stack.Screen name="RunDetail" component={RunDetail} />
          <Stack.Screen name="Diff" component={Diff} />
          <Stack.Screen name="SessionDetail" component={SessionDetail} />
          <Stack.Screen name="AgentSessions" component={AgentSessions} />
          <Stack.Screen name="Group" component={Group} />
          <Stack.Screen name="Terminal" component={Terminal} />
          <Stack.Screen name="Conversation" component={Conversation} />
          <Stack.Screen name="Notifications" component={Notifications} />
          <Stack.Screen name="Settings" component={Settings} />
          <Stack.Screen name="SettingsSection" component={SettingsSectionPage} />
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
