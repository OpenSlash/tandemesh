import { useEffect, useMemo, useState } from 'react'
import {
  ActivityIndicator,
  FlatList,
  Modal,
  Pressable,
  RefreshControl,
  StyleSheet,
  Text,
  View,
  useWindowDimensions,
} from 'react-native'
import { Screen } from '../components/Screen'
import { useTheme, type ThemeColors } from '../lib/theme'
import { TandemeshClient, type Task } from '../lib/api'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useRouter } from '../lib/RouterContext'
import { useI18n } from '../lib/i18n'
import { TaskStatusBadge } from '../components/Status'
import { userFacingError } from '../lib/errors'
import { NotificationBell } from '../components/NotificationBell'
import { FilterChips, Segmented } from '../components/FilterChips'
import { InboxList, RunList } from '../components/WorkLists'

export function TasksScreen() {
  const { host, token } = useSession()
  const { workspace, workspaces, selectWorkspace } = useWorkspace()
  const router = useRouter()
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])

  const [client] = useState(() => new TandemeshClient(host, token))
  const [tasks, setTasks] = useState<Task[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const { width } = useWindowDimensions()
  const columns = width >= 700 ? 2 : 1
  const [switcher, setSwitcher] = useState(false)
  const [filter, setFilter] = useState('')
  const [view, setView] = useState<'inbox' | 'tasks' | 'runs'>('tasks')

  const load = async (reset: boolean) => {
    try {
      const result = await client.tasks(workspace.id, filter || undefined)
      setTasks(result.items)
      setError('')
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      if (reset) setLoading(false)
      setRefreshing(false)
    }
  }

  useEffect(() => {
    setLoading(true)
    void load(true)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [client, workspace.id, filter])

  return (
    <Screen>
      <View style={styles.header}>
        <View style={styles.headerText}>
          <Text style={styles.brand}>Tandemesh</Text>
          <Pressable onPress={() => setSwitcher(true)}>
            <Text style={styles.title}>{workspace.name} ▾</Text>
          </Pressable>
        </View>
        <NotificationBell />
      </View>

      <Segmented
        value={view}
        onChange={setView}
        items={[
          { key: 'inbox', label: t('tasks.view.inbox') },
          { key: 'tasks', label: t('tasks.view.tasks') },
          { key: 'runs', label: t('tasks.view.runs') },
        ]}
      />
      {view === 'tasks' ? (
        <FilterChips
          value={filter}
          onChange={setFilter}
          items={[
            { key: '', label: t('tasks.filter.all') },
            { key: 'open', label: t('tasks.filter.open') },
            { key: 'in_progress', label: t('tasks.filter.progress') },
            { key: 'done', label: t('tasks.filter.done') },
          ]}
        />
      ) : null}

      <Modal visible={switcher} transparent animationType="fade" onRequestClose={() => setSwitcher(false)}>
        <Pressable style={styles.backdrop} onPress={() => setSwitcher(false)}>
          <View style={styles.sheet}>
            {workspaces.map((item) => (
              <Pressable
                key={item.id}
                style={[styles.option, item.id === workspace.id && styles.optionActive]}
                onPress={() => {
                  selectWorkspace(item.id)
                  setSwitcher(false)
                }}
              >
                <Text style={styles.optionText}>{item.name}</Text>
              </Pressable>
            ))}
          </View>
        </Pressable>
      </Modal>

      {view === 'inbox' ? (
        <InboxList />
      ) : view === 'runs' ? (
        <RunList />
      ) : loading ? (
        <View style={styles.center}>
          <ActivityIndicator color={colors.muted} />
        </View>
      ) : error ? (
        <View style={styles.center}>
          <Text style={styles.error}>{error}</Text>
        </View>
      ) : (
        <FlatList
          key={columns}
          data={tasks}
          numColumns={columns}
          columnWrapperStyle={columns > 1 ? styles.columns : undefined}
          keyExtractor={(task) => task.id}
          contentContainerStyle={styles.list}
          refreshControl={
            <RefreshControl
              refreshing={refreshing}
              onRefresh={() => {
                setRefreshing(true)
                void load(false)
              }}
              tintColor={colors.muted}
            />
          }
          ListEmptyComponent={
            <View style={styles.center}>
              <Text style={styles.empty}>{t('tasks.empty')}</Text>
            </View>
          }
          renderItem={({ item }) => (
            <Pressable
              style={[styles.task, columns > 1 && styles.gridItem]}
              onPress={() => router.navigate('TaskDetail', { id: item.id })}
            >
              <Text style={styles.taskTitle}>{item.title || item.id}</Text>
              <View style={styles.taskMeta}>
                <TaskStatusBadge status={item.status} />
              </View>
            </Pressable>
          )}
        />
      )}
    </Screen>
  )
}

const makeStyles = (c: ThemeColors) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: c.bg },
  header: { flexDirection: 'row', alignItems: 'center', paddingHorizontal: 20, paddingVertical: 12, borderBottomWidth: 1, borderBottomColor: c.line },
  headerText: { flex: 1 },
  brand: { color: c.muted, fontSize: 10, letterSpacing: 2, textTransform: 'uppercase' },
  title: { color: c.fg, fontSize: 20, fontWeight: '600', marginTop: 2 },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24 },
  error: { color: c.err, fontSize: 13, textAlign: 'center' },
  empty: { color: c.muted, fontSize: 13 },
  list: { padding: 16, gap: 8, paddingBottom: 110 },
  columns: { gap: 10 },
  gridItem: { flex: 1 },
  task: {
    borderRadius: 8, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 14 },
  taskTitle: { color: c.fg, fontSize: 14 },
  taskMeta: { marginTop: 8 },
  backdrop: { flex: 1, backgroundColor: 'rgba(0,0,0,0.55)', justifyContent: 'flex-end' },
  sheet: { backgroundColor: c.panel, borderTopLeftRadius: 14, borderTopRightRadius: 14, padding: 16, paddingBottom: 28 },
  option: { borderRadius: 8, paddingHorizontal: 12, paddingVertical: 12 },
  optionActive: { backgroundColor: c.panel2 },
  optionText: { color: c.fg, fontSize: 14 },
})
