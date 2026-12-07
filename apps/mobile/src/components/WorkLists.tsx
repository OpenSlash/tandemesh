import { useCallback, useEffect, useMemo, useState, type ReactElement } from 'react'
import { ActivityIndicator, FlatList, Pressable, RefreshControl, StyleSheet, Text, View } from 'react-native'
import { TandemeshClient, type AgentSession, type InboxState, type Run, type Task } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useTheme, type ThemeColors } from '../lib/theme'
import { AttentionTag } from './Attention'
import { FilterChips } from './FilterChips'
import { StatusBadge, TaskStatusBadge } from './Status'
import { SwipeRow } from './SwipeRow'

// Lists refresh on this beat while open, like the web's 30 s inbox refresh but tighter for runs.
const POLL_MS = 15000

/** Loads a list, refreshes it on a timer and on pull, and keeps the last good result. */
function useList<T>(load: () => Promise<T[]>) {
  const { t } = useI18n()
  const [items, setItems] = useState<T[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)

  const reload = useCallback(async () => {
    try {
      setItems(await load())
      setError('')
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setLoading(false)
      setRefreshing(false)
    }
  }, [load, t])

  useEffect(() => {
    setLoading(true)
    void reload()
    const timer = setInterval(() => void reload(), POLL_MS)
    return () => clearInterval(timer)
  }, [reload])

  const refresh = () => {
    setRefreshing(true)
    void reload()
  }
  return { items, setItems, error, loading, refreshing, refresh, reload }
}

interface ListViewProps<T> {
  state: ReturnType<typeof useList<T>>
  empty: string
  keyOf: (item: T) => string
  render: (item: T) => ReactElement
}

function ListView<T>({ state, empty, keyOf, render }: ListViewProps<T>) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  if (state.loading) {
    return (
      <View style={styles.center}>
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }
  return (
    <FlatList
      data={state.items}
      keyExtractor={keyOf}
      contentContainerStyle={styles.list}
      refreshControl={<RefreshControl refreshing={state.refreshing} onRefresh={state.refresh} tintColor={colors.muted} />}
      ListHeaderComponent={state.error && state.items.length ? <Text style={styles.error}>{state.error}</Text> : null}
      ListEmptyComponent={<Text style={state.error ? styles.errorEmpty : styles.empty}>{state.error || empty}</Text>}
      renderItem={({ item }) => render(item)}
    />
  )
}

/** My work: the web's inbox, across workspaces. Swipe a task to move it between states. */
export function InboxList() {
  const { host, token } = useSession()
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(host, token))
  const [tab, setTab] = useState<InboxState>('inbox')
  const [counts, setCounts] = useState<Record<InboxState, number> | null>(null)

  const load = useCallback(async () => {
    const [result, summary] = await Promise.all([client.inbox(tab), client.inboxCounts()])
    setCounts(summary.counts)
    return result.items
  }, [client, tab])
  const state = useList<Task>(load)

  const move = async (task: Task, next: InboxState) => {
    state.setItems((current) => current.filter((item) => item.id !== task.id))
    try {
      await client.setTaskInbox(task.id, next)
    } finally {
      void state.reload()
    }
  }

  const open = (task: Task) => {
    if (!task.inboxReadAt) {
      state.setItems((current) => current.map((item) => (item.id === task.id ? { ...item, inboxReadAt: 'now' } : item)))
      // Read state is a nicety; opening the task must not wait on it.
      client.markTaskRead(task.id).catch(() => {})
    }
    router.navigate('TaskDetail', { id: task.id })
  }

  const actionsFor = (task: Task) => {
    const later = { label: t('inbox.later'), color: colors.warn, onPress: () => void move(task, 'later') }
    const clear = { label: t('inbox.clear'), color: colors.muted, onPress: () => void move(task, 'cleared') }
    const back = { label: t('inbox.inbox'), color: colors.info, onPress: () => void move(task, 'inbox') }
    if (tab === 'inbox') return [later, clear]
    if (tab === 'later') return [back, clear]
    return [back]
  }

  return (
    <View style={styles.fill}>
      <FilterChips
        value={tab}
        onChange={setTab}
        items={[
          { key: 'inbox', label: t('inbox.inbox'), count: counts?.inbox },
          { key: 'later', label: t('inbox.later'), count: counts?.later },
          { key: 'cleared', label: t('inbox.cleared') },
        ]}
      />
      <ListView
        state={state}
        empty={t('inbox.empty')}
        keyOf={(task) => task.id}
        render={(task) => (
          <View style={styles.card}>
            <SwipeRow actions={actionsFor(task)}>
              <Pressable style={styles.row} onPress={() => open(task)}>
                <View style={[styles.dot, !task.inboxReadAt && tab === 'inbox' && styles.dotUnread]} />
                <View style={styles.body}>
                  <Text style={styles.title} numberOfLines={2}>{task.title || task.id}</Text>
                  <View style={styles.meta}>
                    <TaskStatusBadge status={task.status} />
                  </View>
                </View>
              </Pressable>
            </SwipeRow>
          </View>
        )}
      />
    </View>
  )
}

const RUN_FILTERS = ['', 'running', 'queued', 'failed', 'succeeded', 'attention'] as const
type RunFilter = (typeof RUN_FILTERS)[number]

// What a run worked on: the chat message for a session turn, else the work item's title (web runTitle).
function runTitle(run: Run) {
  const prompt = run.prompt?.trim().split('\n')[0]
  const title = run.snapshot?.title?.trim()
  return (run.role === 'chat' ? prompt || title : title || prompt) || run.work?.id || run.id
}

/** Runs across workspaces, newest first, with the web's status filters. */
export function RunList() {
  const { host, token } = useSession()
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(host, token))
  const [filter, setFilter] = useState<RunFilter>('')
  const load = useCallback(async () => (await client.runs(filter)).items, [client, filter])
  const state = useList<Run>(load)

  return (
    <View style={styles.fill}>
      <FilterChips
        value={filter}
        onChange={setFilter}
        items={RUN_FILTERS.map((key) => ({
          key,
          label: key === '' ? t('common.all') : key === 'attention' ? t('sessions.filterNeedsYou') : t(`status.${key}` as TranslationKey),
        }))}
      />
      <ListView
        state={state}
        empty={t('runs.empty')}
        keyOf={(run) => run.id}
        render={(run) => (
          <Pressable style={[styles.card, styles.row]} onPress={() => router.navigate('RunDetail', { id: run.id })}>
            <View style={styles.body}>
              <Text style={styles.title} numberOfLines={2}>{runTitle(run)}</Text>
              <View style={styles.meta}>
                <StatusBadge status={run.status} />
                {run.attention ? <AttentionTag reason={run.attention.reason} /> : null}
                <Text style={styles.metaText} numberOfLines={1}>
                  {[run.agentId, new Date(run.createdAt).toLocaleString()].filter(Boolean).join(' · ')}
                </Text>
              </View>
            </View>
          </Pressable>
        )}
      />
    </View>
  )
}

/** Agent sessions in the current workspace, most recent first, each with what it waits on. */
export function AgentSessionList() {
  const { host, token } = useSession()
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(host, token))
  const load = useCallback(async () => (await client.sessions(workspace.id)).sessions ?? [], [client, workspace.id])
  const state = useList<AgentSession>(load)

  return (
    <ListView
      state={state}
      empty={t('sessions.empty')}
      keyOf={(session) => session.id}
      render={(session) => (
        <Pressable style={[styles.card, styles.row]} onPress={() => router.navigate('SessionDetail', { id: session.id })}>
          <View style={styles.body}>
            <Text style={styles.title} numberOfLines={2}>{session.title || session.id}</Text>
            <View style={styles.meta}>
              <StatusBadge status={session.lastRunStatus || session.status} />
              {session.attention ? <AttentionTag reason={session.attention.reason} /> : null}
              <Text style={styles.metaText} numberOfLines={1}>
                {[session.backend || session.agentId, new Date(session.updatedAt).toLocaleString()].filter(Boolean).join(' · ')}
              </Text>
            </View>
          </View>
        </Pressable>
      )}
    />
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    fill: { flex: 1 },
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24 },
    list: { padding: 16, gap: 8, paddingBottom: 120 },
    empty: { color: c.muted, fontSize: 13, textAlign: 'center', marginTop: 32 },
    errorEmpty: { color: c.err, fontSize: 12, textAlign: 'center', marginTop: 32 },
    error: { color: c.err, fontSize: 12, marginBottom: 8 },
    card: { overflow: 'hidden', borderRadius: 8, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel },
    row: { flexDirection: 'row', alignItems: 'center', gap: 10, padding: 12 },
    dot: { width: 6, height: 6, borderRadius: 3 },
    dotUnread: { backgroundColor: c.fg },
    body: { flex: 1, minWidth: 0 },
    title: { color: c.fg, fontSize: 14, lineHeight: 20 },
    meta: { flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 6 },
    metaText: { flexShrink: 1, color: c.faint, fontSize: 11 },
  })
