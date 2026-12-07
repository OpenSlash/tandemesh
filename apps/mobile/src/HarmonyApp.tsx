import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, Pressable, StyleSheet, Text, View, useWindowDimensions } from 'react-native'
import { AppTabBarView, type AppTabItem } from './components/AppTabBar'
import { PairScreen } from './screens/PairScreen'
import { TasksScreen } from './screens/TasksScreen'
import { SessionsScreen } from './screens/SessionsScreen'
import { ApprovalsScreen } from './screens/ApprovalsScreen'
import { NotificationsScreen } from './screens/NotificationsScreen'
import { SettingsScreen } from './screens/SettingsScreen'
import { TaskDetailScreen } from './screens/TaskDetailScreen'
import { RunDetailScreen } from './screens/RunDetailScreen'
import { DiffScreen } from './screens/DiffScreen'
import { SessionDetailScreen } from './screens/SessionDetailScreen'
import { ConversationScreen } from './screens/ConversationScreen'
import { TandemeshClient, type Workspace } from './lib/api'
import { SessionContext } from './lib/SessionContext'
import { WorkspaceContext } from './lib/WorkspaceContext'
import { RouterContext, type RouteName } from './lib/RouterContext'
import { useI18n } from './lib/i18n'
import { useTheme, type ThemeColors } from './lib/theme'
import { ThemedStatusBar } from './components/ThemedStatusBar'
import { clearSession, loadSession, saveSession, type MobileSession } from './lib/session'

type Tab = 'tasks' | 'sessions' | 'approvals' | 'notifications' | 'settings'

interface RouteState {
  name: RouteName
  params?: Record<string, string>
}

export default function HarmonyApp() {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [session, setSession] = useState<MobileSession | null | undefined>(undefined)

  useEffect(() => {
    void loadSession().then(setSession)
  }, [])

  if (session === undefined) {
    return (
      <View style={styles.center}>
        <ThemedStatusBar />
        <ActivityIndicator color="#d6d9e0" />
      </View>
    )
  }
  if (!session) {
    return (
      <PairScreen
        onPaired={async (host, token) => {
          await saveSession(host, token)
          setSession({ host, token })
        }}
      />
    )
  }
  return <Home session={session} onSignOut={() => { void clearSession(); setSession(null) }} />
}

function Home({ session, onSignOut }: { session: MobileSession; onSignOut: () => void }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(session.host, session.token))
  const [workspaces, setWorkspaces] = useState<Workspace[]>([])
  const [workspaceId, setWorkspaceId] = useState('')
  const [tab, setTab] = useState<Tab>('tasks')
  const [route, setRoute] = useState<RouteState | null>(null)
  const [error, setError] = useState('')
  const [unread, setUnread] = useState(0)
  const [needsYou, setNeedsYou] = useState(0)

  useEffect(() => {
    client
      .workspaces()
      .then((result) => {
        setWorkspaces(result.items)
        setWorkspaceId(result.items[0]?.id ?? '')
      })
      .catch((nextError) => setError(nextError instanceof Error ? nextError.message : 'Failed to load workspace'))
  }, [client])

  useEffect(() => {
    const id = workspaces.find((item) => item.id === workspaceId)?.id ?? workspaces[0]?.id
    if (!id) return
    let cancelled = false
    const load = async () => {
      try {
        const [result, attention] = await Promise.all([client.notifications(id, true), client.attention()])
        if (!cancelled) {
          setUnread(result.notifications.length)
          setNeedsYou(attention.items.length)
        }
      } catch {
        // ignore polling errors
      }
    }
    void load()
    const timer = setInterval(() => void load(), 15000)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [client, workspaces, workspaceId])

  const workspace = workspaces.find((item) => item.id === workspaceId) ?? workspaces[0]
  if (error) {
    return (
      <View style={styles.center}>
        <Text style={styles.error}>{error}</Text>
      </View>
    )
  }
  if (!workspace) {
    return (
      <View style={styles.center}>
        <ActivityIndicator color="#d6d9e0" />
      </View>
    )
  }

  const router = {
    params: route?.params,
    navigate: (name: RouteName, params?: Record<string, string>) => setRoute({ name, params }),
    back: () => setRoute(null),
  }
  const { width, height } = useWindowDimensions()
  const wide = width >= 720 && width > height
  const tabs: AppTabItem[] = [
    { key: 'tasks', label: t('tabs.tasks'), icon: 'tasks' },
    { key: 'sessions', label: t('tabs.sessions'), icon: 'sessions' },
    { key: 'approvals', label: t('tabs.approvals'), icon: 'approvals', badge: needsYou },
    { key: 'notifications', label: t('tabs.alerts'), icon: 'alerts', badge: unread },
    { key: 'settings', label: t('tabs.settings'), icon: 'settings' },
  ]
  const tabBar = (
    <AppTabBarView items={tabs} active={tab} onChange={(key) => setTab(key as Tab)} bottomInset={18} />
  )
  const content = route ? (
    <>
      <Pressable style={styles.back} onPress={() => setRoute(null)}>
        <Text style={styles.backText}>‹ Back</Text>
      </Pressable>
      {route.name === 'TaskDetail' ? <TaskDetailScreen /> : null}
      {route.name === 'SessionDetail' ? <SessionDetailScreen /> : null}
      {route.name === 'Conversation' ? <ConversationScreen /> : null}
      {route.name === 'RunDetail' ? <RunDetailScreen /> : null}
      {route.name === 'Diff' ? <DiffScreen /> : null}
    </>
  ) : (
    <>
      {tab === 'tasks' ? <TasksScreen /> : null}
      {tab === 'sessions' ? <SessionsScreen /> : null}
      {tab === 'approvals' ? <ApprovalsScreen /> : null}
      {tab === 'notifications' ? <NotificationsScreen /> : null}
      {tab === 'settings' ? <SettingsScreen /> : null}
    </>
  )

  return (
    <SessionContext.Provider value={{ host: session.host, token: session.token, onSignOut }}>
      <WorkspaceContext.Provider value={{ workspace, workspaces, selectWorkspace: setWorkspaceId }}>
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
      </WorkspaceContext.Provider>
    </SessionContext.Provider>
  )
}

const makeStyles = (c: ThemeColors) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: c.background, paddingTop: 32 },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.background, paddingTop: 32 },
  body: { flex: 1 },
  wide: { flex: 1, flexDirection: 'row' },
  error: { color: c.danger, fontSize: 12 },
  back: { paddingHorizontal: 16, paddingVertical: 10 },
  backText: { color: c.textMuted, fontSize: 13 },
})
