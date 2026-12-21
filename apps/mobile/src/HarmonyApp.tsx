import { useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { ActivityIndicator, StyleSheet, Text, View } from 'react-native'
import { AppTabBarView, HARMONY_BOTTOM, type AppTabItem } from './components/AppTabBar'
import { PairManualScreen, PairStartScreen, PairTailnetScreen } from './screens/PairScreen'
import { PairingProvider } from './lib/PairingContext'
import { StackHeader } from './components/StackHeader'
import { ContentColumn } from './components/ContentColumn'
import { HARMONY_STATUS_BAR } from './components/Screen'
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
import { TerminalSupport } from './lib/TerminalSupport'
import { TerminalHeader, type TerminalHeaderState } from './lib/TerminalHeader'
import { TerminalHeaderActions } from './components/TerminalHeaderActions'
import { DirectScreen } from './screens/DirectScreen'
import { AssistantScreen } from './screens/AssistantScreen'
import { ConversationScreen } from './screens/ConversationScreen'
import { useScreenKey } from './lib/SessionContext'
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
  const key = useScreenKey(route?.name)
  const { needsYou } = useBadges()
  const tabs: AppTabItem[] = [
    { key: 'mine', label: t('tabs.mine'), icon: 'mine', badge: needsYou },
    { key: 'tasks', label: t('tabs.tasks'), icon: 'tasks' },
    { key: 'agents', label: t('tabs.agents'), icon: 'agents' },
    { key: 'direct', label: t('tabs.direct'), icon: 'direct' },
    { key: 'assistant', label: t('tabs.assistant'), icon: 'assistant' },
  ]
  const tabBar = (
    <AppTabBarView items={tabs} active={tab} onChange={(key) => setTab(key as Tab)} bottomInset={HARMONY_BOTTOM} topInset={HARMONY_STATUS_BAR} />
  )
  const content = route ? (
    <StackPage key={key} route={route} router={router} />
  ) : (
    <View style={styles.underStatusBar}>
      <ContentColumn key={key} besideRail>
        {tab === 'mine' ? <MineScreen /> : null}
        {tab === 'tasks' ? <TasksScreen /> : null}
        {tab === 'agents' ? <AgentsScreen /> : null}
        {tab === 'direct' ? <DirectScreen /> : null}
        {tab === 'assistant' ? <AssistantScreen /> : null}
      </ContentColumn>
    </View>
  )

  return (
    <RouterContext.Provider value={router}>
      <View style={styles.screen}>
        <ThemedStatusBar />
        {/* The tab bar floats over the pages, as a pill or a rail; see AppTabBarView. */}
        <View style={styles.body}>
          {content}
          {route ? null : tabBar}
        </View>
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
        {route ? (
          <StackPage route={route} router={router} />
        ) : (
          <View style={styles.underStatusBar}>
            <ContentColumn>
              <PairStartScreen />
            </ContentColumn>
          </View>
        )}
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
  Terminal: () => <HarmonyTerminal />,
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
  // What the page puts in the header beside its title; only the terminal does.
  const [header, setHeader] = useState<TerminalHeaderState | null>(null)
  return (
    <TerminalHeader.Provider value={setHeader}>
      {/* The header spans the window and fills the status bar, like the native one; the page sits in a column below. */}
      {hasHeader(route.name) ? (
        <StackHeader title={routeTitle(route.name, route.params, t)} onBack={router.back} topInset={HARMONY_STATUS_BAR}
          right={header ? <TerminalHeaderActions header={header} /> : null} />
      ) : (
        <View style={fixed.statusBar} />
      )}
      {/* Diff lines are long and scroll sideways; they use all the width there is. */}
      <ContentColumn full={route.name === 'Diff' || route.name === 'Terminal'}>{PAGES[route.name](route)}</ContentColumn>
    </TerminalHeader.Provider>
  )
}

const makeStyles = (c: ThemeColors) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: c.bg },
  underStatusBar: { flex: 1, paddingTop: HARMONY_STATUS_BAR },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg, paddingTop: HARMONY_STATUS_BAR },
  body: { flex: 1 },
  error: { color: c.err, fontSize: 12 },
})

const fixed = StyleSheet.create({ statusBar: { height: HARMONY_STATUS_BAR } })

// A waiting terminal may also be opened from Needs You on older devices.
function HarmonyTerminal() {
  const { t } = useI18n()
  const { colors } = useTheme()
  const supported = useContext(TerminalSupport)
  if (!supported) return <Text style={{ color: colors.fg }}>{t('terminal.harmonyVersion')}</Text>
  const { TerminalScreen } = require('./screens/TerminalScreen') as typeof import('./screens/TerminalScreen')
  // The Harmony stack only mounts its top page.
  return <TerminalScreen focused />
}
