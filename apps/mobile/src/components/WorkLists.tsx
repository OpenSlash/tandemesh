import { useCallback, useEffect, useMemo, useState, type ReactElement } from 'react'
import { ActivityIndicator, FlatList, RefreshControl, StyleSheet, Text, View } from 'react-native'
import { ASSISTANT_ROLE, TandemeshClient, type Agent, type AgentSession, type Group, type AttentionItem, type WorkState, type InboxState, type Machine, type Run, type Task } from '../lib/api'
import { useAgentName } from '../lib/useAgentName'
import { useBadges } from '../lib/useBadges'
import { userFacingError } from '../lib/errors'
import { formatDate, formatTime, useI18n, type TranslationKey } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useTheme, type ThemeColors } from '../lib/theme'
import { ChevronRight, UsersRound } from 'lucide-react-native'
import { AttentionTag } from './Attention'
import { FilterChips } from './FilterChips'
import { RuntimeIcon, registryIds } from './HostIcons'
import { MetaText, Row } from './Row'
import { StatusBadge, TaskStatusBadge } from './Status'
import { SwipeRow } from './SwipeRow'
import { Assignees } from './Assignees'
import { isLocalTask, useSourceName } from './TaskSource'

// Lists refresh on this beat while open, like the web's 30 s inbox refresh but tighter for runs.
const POLL_MS = 15000

/** Loads a list, refreshes it on a timer and on pull, and keeps the last good result. */
export function useList<T>(load: () => Promise<T[]>) {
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

export type ListState<T> = ReturnType<typeof useList<T>>

interface ListViewProps<T> {
  state: ListState<T>
  empty: string
  keyOf: (item: T) => string
  render: (item: T) => ReactElement
}

/** A pull-to-refresh list of rows with its loading, error and empty states. */
export function ListView<T>({ state, empty, keyOf, render }: ListViewProps<T>) {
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
  const workspaceName = useWorkspaceName()
  const sourceName = useSourceName()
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
          <SwipeRow actions={actionsFor(task)}>
            <Row
              title={task.title || task.id}
              leading={<View style={[styles.dot, !task.inboxReadAt && tab === 'inbox' && styles.dotUnread]} />}
              meta={
                <>
                  <TaskStatusBadge status={task.status} />
                  <MetaText>{[workspaceName(task.workspaceId), sourceName(isLocalTask(task) ? 'local' : task.provider)].filter(Boolean).join(' · ')}</MetaText>
                </>
              }
              trailing={<Assignees task={task} />}
              onPress={() => open(task)}
            />
          </SwipeRow>
        )}
      />
    </View>
  )
}

/** Tasks of the current workspace by status; the top bar switches the workspace. */
export function TaskList() {
  const { host, token } = useSession()
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(host, token))
  const sourceName = useSourceName()
  const [filter, setFilter] = useState('')
  const load = useCallback(async () => (await client.tasks(workspace.id, filter || undefined)).items, [client, workspace.id, filter])
  const state = useList<Task>(load)

  return (
    <View style={styles.fill}>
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
      <ListView
        state={state}
        empty={t('tasks.empty')}
        keyOf={(task) => task.id}
        render={(task) => (
          <Row
            title={task.title || task.id}
            meta={
              <>
                <TaskStatusBadge status={task.status} />
                <MetaText>{[sourceName(isLocalTask(task) ? 'local' : task.provider), task.workId].filter(Boolean).join(' · ')}</MetaText>
              </>
            }
            trailing={<Assignees task={task} />}
            onPress={() => router.navigate('TaskDetail', { id: task.id })}
          />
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

/** Runs of the current workspace, newest first, with the web's status filters. */
export function RunList() {
  const { host, token } = useSession()
  const agentName = useAgentName()
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(host, token))
  const { workspace } = useWorkspace()
  const [filter, setFilter] = useState<RunFilter>('')
  const load = useCallback(async () => (await client.runs(workspace.id, filter)).items, [client, workspace.id, filter])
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
          <Row
            title={runTitle(run)}
            onPress={() => router.navigate('RunDetail', { id: run.id })}
            meta={
              <>
                <StatusBadge status={run.status} />
                {run.attention ? <AttentionTag reason={run.attention.reason} /> : null}
                <MetaText>{[agentName(run.agentId), shortTime(run.createdAt)].filter(Boolean).join(' · ')}</MetaText>
              </>
            }
          />
        )}
      />
    </View>
  )
}

/** Agent sessions in the current workspace, most recent first, each with what it waits on. */
/**
 * Agent sessions, newest first: one agent's when agentId is set, otherwise
 * every agent's but the assistant's, whose chats have a tab of their own.
 */
export function AgentSessionList({ agentId }: { agentId?: string }) {
  const { host, token } = useSession()
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const router = useRouter()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [machines, setMachines] = useState<Machine[]>([])
  const load = useCallback(async () => {
    const [result, machineResult] = await Promise.all([
      client.sessions(workspace.id, { agentId, excludeRole: ASSISTANT_ROLE }),
      client.machines().catch(() => ({ items: [] as Machine[] })),
    ])
    setMachines(machineResult.items)
    return result.sessions ?? []
  }, [client, workspace.id, agentId])
  const state = useList<AgentSession>(load)
  const icons = useMemo(() => registryIds(machines), [machines])

  return (
    <ListView
      state={state}
      empty={t('sessions.empty')}
      keyOf={(session) => session.id}
      render={(session) => {
        const runtime = session.backend || session.agentId
        return (
          <Row
            title={session.title || session.id}
            leading={<RuntimeIcon registryId={icons.get(runtime)} name={runtime} size={16} />}
            onPress={() => router.navigate('SessionDetail', { id: session.id })}
            meta={
              <>
                <StatusBadge status={session.lastRunStatus || session.status} />
                {session.attention ? <AttentionTag reason={session.attention.reason} /> : null}
                <MetaText>{shortTime(session.updatedAt)}</MetaText>
              </>
            }
          />
        )
      }}
    />
  )
}

/** The workspace's agents, as the web's Agents page lists them; each opens its sessions. */
export function AgentList() {
  const { host, token } = useSession()
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const router = useRouter()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [machines, setMachines] = useState<Machine[]>([])
  const load = useCallback(async () => {
    const [result, machineResult] = await Promise.all([
      client.agents(workspace.id),
      client.machines().catch(() => ({ items: [] as Machine[] })),
    ])
    setMachines(machineResult.items)
    // The assistant has a tab of its own.
    return result.items.filter((agent) => agent.role !== ASSISTANT_ROLE)
  }, [client, workspace.id])
  const state = useList<Agent>(load)
  const icons = useMemo(() => registryIds(machines), [machines])
  const { colors } = useTheme()

  return (
    <ListView
      state={state}
      empty={t('agents.empty')}
      keyOf={(agent) => agent.id}
      render={(agent) => {
        const machine = machines.find((entry) => entry.id === agent.machineId)
        return (
          <Row
            title={agent.name}
            leading={<RuntimeIcon registryId={icons.get(agent.backend)} name={agent.backend} size={16} />}
            onPress={() => router.navigate('AgentSessions', { id: agent.id, name: agent.name })}
            meta={<MetaText>{[agent.backend, machine?.name ?? t('agents.anyMachine')].join(' · ')}</MetaText>}
            trailing={<ChevronRight color={colors.faint} size={15} />}
          />
        )
      }}
    />
  )
}

/** The workspace's groups, as the web's Groups page lists them; each opens its members. */
export function GroupList() {
  const { host, token } = useSession()
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  const [client] = useState(() => new TandemeshClient(host, token))
  const load = useCallback(async () => (await client.groups(workspace.id)).items ?? [], [client, workspace.id])
  const state = useList<Group>(load)
  return (
    <ListView
      state={state}
      empty={t('groups.empty')}
      keyOf={(group) => group.id}
      render={(group) => (
        <Row
          title={group.name}
          leading={<UsersRound size={16} color={colors.muted} strokeWidth={1.8} />}
          onPress={() => router.navigate('Group', { id: group.id, name: group.name })}
          meta={group.description ? <MetaText>{group.description}</MetaText> : undefined}
          trailing={<ChevronRight color={colors.faint} size={15} />}
        />
      )}
    />
  )
}

/**
 * Runs and sessions waiting on the signed-in person, across workspaces: the web's
 * "Needs you" filter. Acting happens on the run or session itself.
 */
export function AttentionList() {
  const { host, token } = useSession()
  const { t } = useI18n()
  const router = useRouter()
  const { needsYou } = useBadges()
  const workspaceName = useWorkspaceName()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [overview, setOverview] = useState(false)
  const load = useCallback(async () => {
    const result = await client.attention()
    return overview ? result.work ?? [] : result.items ?? []
  }, [client, overview, needsYou]) // eslint-disable-line react-hooks/exhaustive-deps
  const state = useList<AttentionItem | WorkState>(load)
  return <>
    <FilterChips items={[
      { key: 'attention', label: t('sessions.filterNeedsYou'), count: needsYou },
      { key: 'work', label: t('work.title') },
    ]} value={overview ? 'work' : 'attention'} onChange={key => setOverview(key === 'work')} />
    <ListView
      state={state}
      empty={t('attention.empty')}
      keyOf={item => 'reason' in item ? `${item.reason}:${item.ref}` : `${item.kind}:${item.id}`}
      render={item => 'reason' in item ? (
        <Row title={item.title} onPress={() => {
          if (item.conversationId) router.navigate('Conversation', { id: item.conversationId })
          else if (item.terminalId) router.navigate('Terminal', { id: item.terminalId, workspaceId: item.workspaceId })
          else if (item.runId) router.navigate('RunDetail', { id: item.runId })
          else if (item.sessionId) router.navigate('SessionDetail', { id: item.sessionId })
        }} meta={<>
          <AttentionTag reason={item.reason} />
          <MetaText>{[workspaceName(item.workspaceId), shortTime(item.since)].filter(Boolean).join(' · ')}</MetaText>
        </>} />
      ) : (
        <Row title={item.title || item.id} onPress={() => item.kind === 'terminal'
          ? router.navigate('Terminal', { id: item.id, workspaceId: item.workspaceId })
          : router.navigate('Conversation', { id: item.id })} meta={<>
          <MetaText>{[t(`work.${item.state}`), !item.online && t('work.offline'), item.stale && t('work.stale'), item.source, shortTime(item.updatedAt)].filter(Boolean).join(' · ')}</MetaText>
          <MetaText>{[workspaceName(item.workspaceId), item.machineId, item.folder].filter(Boolean).join(' · ')}</MetaText>
        </>} />
      )}
    />
  </>
}

/**
 * The workspace a row belongs to, for lists that span workspaces; nothing when there is
 * only one, since then it says nothing.
 */
function useWorkspaceName(): (id?: string) => string | undefined {
  const { workspaces } = useWorkspace()
  return (id) => (workspaces.length > 1 && id ? workspaces.find((item) => item.id === id)?.name : undefined)
}

/** Today's time, or the date for older entries: enough to tell rows apart on a phone. */
export function shortTime(value?: string) {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  const sameDay = date.toDateString() === new Date().toDateString()
  return sameDay
    ? formatTime(date, { hour: '2-digit', minute: '2-digit' })
    : formatDate(date, { month: 'short', day: 'numeric' })
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    fill: { flex: 1 },
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24 },
    list: { paddingBottom: 120 },
    empty: { color: c.muted, fontSize: 13, textAlign: 'center', marginTop: 40 },
    errorEmpty: { color: c.err, fontSize: 12, textAlign: 'center', marginTop: 40, paddingHorizontal: 24 },
    error: { color: c.err, fontSize: 12, paddingHorizontal: 16, paddingVertical: 8 },
    dot: { width: 6, height: 6, borderRadius: 3 },
    dotUnread: { backgroundColor: c.fg },
  })
