import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { ActivityIndicator, StyleSheet, View } from 'react-native'
import { AppTabBarView, HARMONY_BOTTOM, type AppTabItem } from './components/AppTabBar'
import { PairManualScreen, PairStartScreen, PairTailnetScreen } from './screens/PairScreen'
import { PairingProvider } from './lib/PairingContext'
import { StackHeader } from './components/StackHeader'
import { ContentColumn } from './components/ContentColumn'
import { useLayout } from './lib/layout'
import { hasHeader, routeTitle } from './navigation/routes'
import { useStack, type RouteState } from './navigation/useStack'
import { MineScreen } from './screens/MineScreen'
import { TasksScreen } from './screens/TasksScreen'
import { NotificationsScreen } from './screens/NotificationsScreen'
import { SettingsScreen, SettingsSectionScreen } from './screens/SettingsScreen'
import { TaskDetailScreen } from './screens/TaskDetailScreen'
import { RunDetailScreen } from './screens/RunDetailScreen'
import { DiffScreen } from './screens/DiffScreen'
import { SessionDetailScreen } from './screens/SessionDetailScreen'
import { AgentSessionsScreen } from './screens/AgentSessionsScreen'
import { GroupScreen } from './screens/GroupScreen'
import { AgentsScreen } from './screens/AgentsScreen'
import { DirectScreen } from './screens/DirectScreen'
import { AssistantScreen } from './screens/AssistantScreen'
import { ConversationScreen } from './screens/ConversationScreen'
import { ConnectionGate } from './components/ConnectionGate'
import { BadgesProvider, useBadges } from './lib/useBadges'
import { RouterContext, type RouterValue } from './lib/RouterContext'
import { useI18n } from './lib/i18n'
import { useTheme, type ThemeColors } from './lib/theme'
import { ThemedStatusBar } from './components/ThemedStatusBar'
import { clearSession, loadSession, saveSession, type MobileSession } from './lib/session'
import { resumeTailnet } from './lib/tailnet'

type Tab = 'mine' | 'tasks' | 'agents' | 'direct' | 'assistant'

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
      <PairingProvider
        onPaired={async (next) => {
          await saveSession(next)
          setSession(next)
        }}
      >
        <PairFlow />
      </PairingProvider>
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
  const [tab, setTab] = useState<Tab>('mine')
  // A stack, so a page opened from another (settings, then one section) goes back to it.
  const { route, router } = useStack()
  const { needsYou } = useBadges()
  const { rail: wide } = useLayout()
  const tabs: AppTabItem[] = [
    { key: 'mine', label: t('tabs.mine'), icon: 'mine', badge: needsYou },
    { key: 'tasks', label: t('tabs.tasks'), icon: 'tasks' },
    { key: 'agents', label: t('tabs.agents'), icon: 'agents' },
    { key: 'direct', label: t('tabs.direct'), icon: 'direct' },
    { key: 'assistant', label: t('tabs.assistant'), icon: 'assistant' },
  ]
  const tabBar = (
    <AppTabBarView items={tabs} active={tab} onChange={(key) => setTab(key as Tab)} bottomInset={HARMONY_BOTTOM} />
  )
  // Diff lines are long and scroll sideways; they use all the width there is.
  const content = route ? (
    <ContentColumn full={route.name === 'Diff'}>
      <StackPage route={route} router={router} />
    </ContentColumn>
  ) : (
    <ContentColumn besideRail>
      {tab === 'mine' ? <MineScreen /> : null}
      {tab === 'tasks' ? <TasksScreen /> : null}
      {tab === 'agents' ? <AgentsScreen /> : null}
      {tab === 'direct' ? <DirectScreen /> : null}
      {tab === 'assistant' ? <AssistantScreen /> : null}
    </ContentColumn>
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

/** The pairing pages, under the same header as the pages of the app once paired. */
function PairFlow() {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const { route, router } = useStack()
  return (
    <RouterContext.Provider value={router}>
      <View style={styles.screen}>
        <ThemedStatusBar />
        <ContentColumn>{route ? <StackPage route={route} router={router} /> : <PairStartScreen />}</ContentColumn>
      </View>
    </RouterContext.Provider>
  )
}

const PAGES: Record<RouteState['name'], (route: RouteState) => ReactNode> = {
  TaskDetail: () => <TaskDetailScreen />,
  RunDetail: () => <RunDetailScreen />,
  Diff: () => <DiffScreen />,
  SessionDetail: () => <SessionDetailScreen />,
  AgentSessions: () => <AgentSessionsScreen />,
  Group: () => <GroupScreen />,
  Conversation: () => <ConversationScreen />,
  Notifications: () => <NotificationsScreen />,
  Settings: () => <SettingsScreen />,
  SettingsSection: (route) => <SettingsSectionScreen key={route.params?.section} />,
  PairManual: () => <PairManualScreen />,
  PairTailnet: () => <PairTailnetScreen />,
}

/** A pushed page with the header the native stack gives it on iOS and Android. */
function StackPage({ route, router }: { route: RouteState; router: RouterValue }) {
  const { t } = useI18n()
  return (
    <>
      {hasHeader(route.name) ? <StackHeader title={routeTitle(route.name, route.params, t)} onBack={router.back} /> : null}
      {PAGES[route.name](route)}
    </>
  )
}

const makeStyles = (c: ThemeColors) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: c.bg, paddingTop: 32 },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg, paddingTop: 32 },
  body: { flex: 1 },
  wide: { flex: 1, flexDirection: 'row' },
  error: { color: c.err, fontSize: 12 },
})
