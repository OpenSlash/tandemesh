import { useContext, useState, type ReactNode } from 'react'
import { ActivityIndicator, StyleSheet, Text, View } from 'react-native'
import { AppTabBarView, HARMONY_BOTTOM, type AppTabItem } from './components/AppTabBar'
import { PairManualScreen, PairStartScreen, PairTailnetScreen } from './screens/PairScreen'
import { PairingProvider } from './lib/PairingContext'
import { StackHeader } from './components/StackHeader'
import { ContentColumn } from './components/ContentColumn'
import { HARMONY_STATUS_BAR } from './components/Screen'
import { hasHeader, routeTitle } from './navigation/routes'
import { useStack, type StackEntry } from './navigation/useStack'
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
import { PageHeader, type PageHeaderState } from './lib/PageHeader'
import { PageHeaderActions } from './components/PageHeaderActions'
import { DirectScreen } from './screens/DirectScreen'
import { AssistantScreen } from './screens/AssistantScreen'
import { ConversationScreen } from './screens/ConversationScreen'
import { useScreenKey } from './lib/SessionContext'
import { ConnectionGate } from './components/ConnectionGate'
import { BadgesProvider, useBadges } from './lib/useBadges'
import { RouterContext, type RouteName } from './lib/RouterContext'
import { useI18n } from './lib/i18n'
import { useTheme } from './lib/theme'
import { ThemedStatusBar } from './components/ThemedStatusBar'
import { useSavedSession } from './lib/useSavedSession'
import { SessionUnreadable } from './components/SessionUnreadable'

type Tab = 'mine' | 'tasks' | 'agents' | 'direct' | 'assistant'

export default function HarmonyApp() {
  return (
    <>
      {/* Above every state of the app: without one, the bar's text turns white. */}
      <ThemedStatusBar />
      <Pages />
    </>
  )
}

function Pages() {
  const { colors } = useTheme()
  const { session, unreadable, retry, signOut, update, pair } = useSavedSession()

  if (unreadable) return <SessionUnreadable onRetry={retry} onSignOut={signOut} />
  if (session === undefined) {
    return (
      <View className="flex-1 items-center justify-center bg-bg" style={styles.underStatusBar}>
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }
  if (!session) {
    return (
      <PairingProvider
        onPaired={pair}
      >
        <PairFlow />
      </PairingProvider>
    )
  }
  return (
    <ConnectionGate session={session} onSessionChange={update} onSignOut={signOut}>
      <BadgesProvider>
        <Home />
      </BadgesProvider>
    </ConnectionGate>
  )
}

function Home() {
  const { t } = useI18n()
  const [tab, setTab] = useState<Tab>('mine')
  // A stack, so a page opened from another (settings, then one section) goes back to it.
  const { stack, router } = useStack()
  const key = useScreenKey()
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
  const content = (
    <View className="flex-1" style={styles.underStatusBar}>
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
      <View className="flex-1 bg-bg">
        {/* The tab bar floats over the pages, as a pill or a rail; see AppTabBarView. */}
        <View className="flex-1">
          <Layer covered={stack.length > 0}>{content}</Layer>
          {stack.length > 0 ? null : tabBar}
          <StackPages stack={stack} />
        </View>
      </View>
    </RouterContext.Provider>
  )
}

/** The pairing pages, under the same header as the pages of the app once paired. */
function PairFlow() {
  const { stack, router } = useStack()
  return (
    <View className="flex-1 bg-bg">
      <RouterContext.Provider value={router}>
        <Layer covered={stack.length > 0}>
          <View className="flex-1" style={styles.underStatusBar}>
            <ContentColumn>
              <PairStartScreen />
            </ContentColumn>
          </View>
        </Layer>
      </RouterContext.Provider>
      <StackPages stack={stack} />
    </View>
  )
}

/**
 * Pages below the top one stay, as in the native stacks, so going back finds them where they
 * were. They keep their size too: a list without one would lose its place.
 */
function Layer({ covered, children }: { covered: boolean; children: ReactNode }) {
  return (
    <View className="absolute inset-0 bg-bg" pointerEvents={covered ? 'none' : 'auto'} accessibilityElementsHidden={covered}
      importantForAccessibility={covered ? 'no-hide-descendants' : 'auto'}>
      {children}
    </View>
  )
}

function StackPages({ stack }: { stack: StackEntry[] }) {
  return stack.map((entry, index) => {
    const top = index === stack.length - 1
    return (
      <RouterContext.Provider key={entry.id} value={entry.router}>
        <Layer covered={!top}><StackPage entry={entry} focused={top} /></Layer>
      </RouterContext.Provider>
    )
  })
}

const PAGES: Record<RouteName, (entry: StackEntry, focused: boolean) => ReactNode> = {
  TaskDetail: () => <TaskDetailScreen />,
  RunDetail: () => <RunDetailScreen />,
  Diff: () => <DiffScreen />,
  SessionDetail: () => <SessionDetailScreen />,
  AgentSessions: () => <AgentSessionsScreen />,
  Group: () => <GroupScreen />,
  Terminal: (_, focused) => <HarmonyTerminal focused={focused} />,
  Conversation: () => <ConversationScreen />,
  Notifications: () => <NotificationsScreen />,
  Settings: () => <SettingsScreen />,
  SettingsSection: () => <SettingsSectionScreen />,
  PairManual: () => <PairManualScreen />,
  PairTailnet: () => <PairTailnetScreen />,
}

/** A pushed page with the header the native stack gives it on iOS and Android. */
function StackPage({ entry, focused }: { entry: StackEntry; focused: boolean }) {
  const { t } = useI18n()
  const { name, router } = entry
  const key = useScreenKey(name)
  // The name and controls a terminal or a chat puts in the header.
  const [header, setHeader] = useState<PageHeaderState | null>(null)
  return (
    <PageHeader.Provider value={setHeader}>
      {/* The header spans the window and fills the status bar, like the native one; the page sits in a column below. */}
      {hasHeader(name) ? (
        <StackHeader title={header?.title ?? routeTitle(name, router.params, t)} status={header?.status} onBack={router.back} topInset={HARMONY_STATUS_BAR}
          right={header ? <PageHeaderActions header={header} /> : null} />
      ) : (
        <View style={fixed.statusBar} />
      )}
      {/* Diff lines are long and scroll sideways; they use all the width there is. */}
      <ContentColumn key={key} full={name === 'Diff' || name === 'Terminal'}>{PAGES[name](entry, focused)}</ContentColumn>
    </PageHeader.Provider>
  )
}

const styles = StyleSheet.create({ underStatusBar: { paddingTop: HARMONY_STATUS_BAR } })

const fixed = StyleSheet.create({ statusBar: { height: HARMONY_STATUS_BAR } })

// A waiting terminal may also be opened from Needs You on older devices.
function HarmonyTerminal({ focused }: { focused: boolean }) {
  const { t } = useI18n()
  const supported = useContext(TerminalSupport)
  if (!supported) return <Text className="text-fg">{t('terminal.harmonyVersion')}</Text>
  const { TerminalScreen } = require('./screens/TerminalScreen') as typeof import('./screens/TerminalScreen')
  return <TerminalScreen focused={focused} />
}
