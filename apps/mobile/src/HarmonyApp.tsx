import { useCallback, useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, Pressable, StyleSheet, Text, View, useWindowDimensions } from 'react-native'
import { AppTabBarView, type AppTabItem } from './components/AppTabBar'
import { PairScreen } from './screens/PairScreen'
import { TasksScreen } from './screens/TasksScreen'
import { SessionsScreen } from './screens/SessionsScreen'
import { NotificationsScreen } from './screens/NotificationsScreen'
import { SettingsScreen } from './screens/SettingsScreen'
import { TaskDetailScreen } from './screens/TaskDetailScreen'
import { RunDetailScreen } from './screens/RunDetailScreen'
import { DiffScreen } from './screens/DiffScreen'
import { SessionDetailScreen } from './screens/SessionDetailScreen'
import { ConversationScreen } from './screens/ConversationScreen'
import { ConnectionGate } from './components/ConnectionGate'
import { BadgesProvider, useBadges } from './lib/useBadges'
import { RouterContext, type RouteName } from './lib/RouterContext'
import { useI18n } from './lib/i18n'
import { useTheme, type ThemeColors } from './lib/theme'
import { ThemedStatusBar } from './components/ThemedStatusBar'
import { clearSession, loadSession, saveSession, type MobileSession } from './lib/session'
import { resumeTailnet } from './lib/tailnet'

type Tab = 'tasks' | 'sessions' | 'settings'

interface RouteState {
  name: RouteName
  params?: Record<string, string>
}

export default function HarmonyApp() {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [session, setSession] = useState<MobileSession | null | undefined>(undefined)

  useEffect(() => {
    // The node comes up first so a plane on the tailnet answers the first probe.
    void resumeTailnet()
      .catch(() => undefined) // without the node the other addresses still work
      .then(loadSession)
      .then(setSession)
  }, [])

  const signOut = useCallback(() => {
    void clearSession()
    setSession(null)
  }, [])

  const updateSession = (next: MobileSession) => {
    void saveSession(next)
    setSession(next)
  }

  if (session === undefined) {
    return (
      <View style={styles.center}>
        <ThemedStatusBar />
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }
  if (!session) {
    return (
      <PairScreen
        onPaired={async (next) => {
          await saveSession(next)
          setSession(next)
        }}
      />
    )
  }
  return (
    <ConnectionGate session={session} onSessionChange={updateSession} onSignOut={signOut}>
      <BadgesProvider>
        <Home />
      </BadgesProvider>
    </ConnectionGate>
  )
}

function Home() {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [tab, setTab] = useState<Tab>('tasks')
  const [route, setRoute] = useState<RouteState | null>(null)
  const { width, height } = useWindowDimensions()
  const { needsYou } = useBadges()

  const router = {
    params: route?.params,
    navigate: (name: RouteName, params?: Record<string, string>) => setRoute({ name, params }),
    back: () => setRoute(null),
  }
  const wide = width >= 720 && width > height
  const tabs: AppTabItem[] = [
    { key: 'tasks', label: t('tabs.tasks'), icon: 'tasks' },
    { key: 'sessions', label: t('tabs.sessions'), icon: 'sessions', badge: needsYou },
    { key: 'settings', label: t('tabs.settings'), icon: 'settings' },
  ]
  const tabBar = (
    <AppTabBarView items={tabs} active={tab} onChange={(key) => setTab(key as Tab)} bottomInset={18} />
  )
  const content = route ? (
    <>
      <Pressable style={styles.back} onPress={() => setRoute(null)}>
        <Text style={styles.backText}>‹ {t('common.back')}</Text>
      </Pressable>
      {route.name === 'TaskDetail' ? <TaskDetailScreen /> : null}
      {route.name === 'SessionDetail' ? <SessionDetailScreen /> : null}
      {route.name === 'Conversation' ? <ConversationScreen /> : null}
      {route.name === 'RunDetail' ? <RunDetailScreen /> : null}
      {route.name === 'Diff' ? <DiffScreen /> : null}
      {route.name === 'Notifications' ? <NotificationsScreen /> : null}
    </>
  ) : (
    <>
      {tab === 'tasks' ? <TasksScreen /> : null}
      {tab === 'sessions' ? <SessionsScreen /> : null}
      {tab === 'settings' ? <SettingsScreen /> : null}
    </>
  )

  return (
    <RouterContext.Provider value={router}>
      <View style={styles.screen}>
        <ThemedStatusBar />
        {wide && !route ? (
          <View style={styles.wide}>
            {tabBar}
            <View style={styles.body}>{content}</View>
          </View>
        ) : (
          <>
            <View style={styles.body}>{content}</View>
            {route ? null : tabBar}
          </>
        )}
      </View>
    </RouterContext.Provider>
  )
}

const makeStyles = (c: ThemeColors) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: c.bg, paddingTop: 32 },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg, paddingTop: 32 },
  body: { flex: 1 },
  wide: { flex: 1, flexDirection: 'row' },
  error: { color: c.err, fontSize: 12 },
  back: { paddingHorizontal: 16, paddingVertical: 10 },
  backText: { color: c.muted, fontSize: 13 },
})
