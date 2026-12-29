import { useCallback, useEffect, useState, type ReactElement } from 'react'
import { ActivityIndicator, RefreshControl, StyleSheet, Text, View } from 'react-native'
import { ASSISTANT_ROLE, TandemeshClient, type Agent, type AgentSession, type Group, type AttentionItem, type InboxState, type Machine, type Run, type Task } from '../lib/api'
import { useAgentName } from '../lib/useAgentName'
import { useBadges } from '../lib/useBadges'
import { userFacingError } from '../lib/errors'
import { formatDate, formatTime, useI18n, type TranslationKey } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useConnectivity, useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useTheme } from '../lib/theme'
import { ChevronRight, UsersRound } from 'lucide-react-native'
import { Icon } from './ui/icon'
import { AgentFace } from './AgentFace'
import { AttentionTag } from './Attention'
import { FilterChips } from './ui/filter-chips'
import { MetaText, Row } from './ui/row'
import { StatusBadge, TaskExecutionBadge, TaskStatusBadge } from './Status'
import { SwipeList, SwipeRow } from './SwipeRow'
import { Assignees } from './Assignees'
import { isLocalTask, useSourceName } from './TaskSource'
import { readableWorkId, shortWorkId } from '../lib/utils'

// Lists refresh on this beat while open, like the web's 30 s inbox refresh but tighter for runs.
const POLL_MS = 15000

/**
 * Loads a list, refreshes it on a timer and on pull, and keeps the last good result. What
 * the phone kept shows first, so `load` asks only the client it is given.
 */
export function useList<T>(client: TandemeshClient, load: (from: TandemeshClient) => Promise<T[]>) {
  const { t } = useI18n()
  const [items, setItems] = useState<T[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const { reconnects } = useConnectivity()

  const reload = useCallback(async () => {
    try {
      setItems(await load(client))
      setError('')
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setLoading(false)
      setRefreshing(false)
    }
  }, [client, load, t])

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    // Another filter's rows must not stand in for this one's when nothing answers.
    setItems([])
    void load(client.saved)
      .then((kept) => {
        if (cancelled) return
        setItems(kept)
        setLoading(false)
      })
      .catch(() => {
        // Nothing kept: the spinner stays until the plane answers.
      })
    void reload()
    const timer = setInterval(() => void reload(), POLL_MS)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [client, load, reload])

  useEffect(() => {
    if (reconnects) void reload()
  }, [reconnects, reload])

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
  // While the plane is away the strip says so for the whole app.
  const { offline } = useConnectivity()
  if (state.loading) {
    return (
      <View className="flex-1 items-center justify-center p-6">
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }
  return (
    <SwipeList
      data={state.items}
      keyExtractor={keyOf}
      contentContainerStyle={styles.list}
      refreshControl={<RefreshControl refreshing={state.refreshing} onRefresh={state.refresh} tintColor={colors.muted} />}
      ListHeaderComponent={state.error && state.items.length && !offline ? <Text className="px-4 py-2 text-err text-sm">{state.error}</Text> : null}
      ListEmptyComponent={<Text className={state.error ? 'px-6 mt-10 text-err text-sm text-center' : 'mt-10 text-muted text-base text-center'}>{state.error || empty}</Text>}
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
  const [client] = useState(() => new TandemeshClient(host, token))
  const workspaceName = useWorkspaceName()
  const sourceName = useSourceName()
  const [tab, setTab] = useState<InboxState>('inbox')
  const [counts, setCounts] = useState<Record<InboxState, number> | null>(null)

  const load = useCallback(async (from: TandemeshClient) => {
    const [result, summary] = await Promise.all([from.inbox(tab), from.inboxCounts()])
    setCounts(summary.counts)
    return result.items
  }, [tab])
  const state = useList<Task>(client, load)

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
    <View className="flex-1">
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
              unread={tab === 'inbox' ? !task.inboxReadAt : undefined}
              meta={
                <>
                  <TaskStatusBadge status={task.status} />
                  <TaskExecutionBadge task={task} />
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
  const [client] = useState(() => new TandemeshClient(host, token))
  const sourceName = useSourceName()
  const [filter, setFilter] = useState('')
  const load = useCallback(async (from: TandemeshClient) => (await from.tasks(workspace.id, filter || undefined)).items, [workspace.id, filter])
  const state = useList<Task>(client, load)

  return (
    <View className="flex-1">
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
                <TaskExecutionBadge task={task} />
                <MetaText>{[sourceName(isLocalTask(task) ? 'local' : task.provider), shortWorkId(task.workId)].filter(Boolean).join(' · ')}</MetaText>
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
  return (run.role === 'chat' ? prompt || title : title || prompt) || readableWorkId(run.work?.id) || run.id
}

/** Runs of the current workspace, newest first, with the web's status filters. */
export function RunList() {
  const { host, token } = useSession()
  const agentName = useAgentName()
  const { t } = useI18n()
  const router = useRouter()
  const [client] = useState(() => new TandemeshClient(host, token))
  const { workspace } = useWorkspace()
  const [filter, setFilter] = useState<RunFilter>('')
  const load = useCallback(async (from: TandemeshClient) => (await from.runs(workspace.id, filter)).items, [workspace.id, filter])
  const state = useList<Run>(client, load)

  return (
    <View className="flex-1">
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
  const load = useCallback(async (from: TandemeshClient) => {
    return (await from.sessions(workspace.id, { agentId, excludeRole: ASSISTANT_ROLE })).sessions ?? []
  }, [workspace.id, agentId])
  const state = useList<AgentSession>(client, load)

  return (
    <ListView
      state={state}
      empty={t('sessions.empty')}
      keyOf={(session) => session.id}
      render={(session) => (
        <Row
          title={session.title || session.id}
          leading={<AgentFace id={session.agentId} />}
          onPress={() => router.navigate('SessionDetail', { id: session.id })}
          meta={
            <>
              <StatusBadge status={session.lastRunStatus || session.status} />
              {session.attention ? <AttentionTag reason={session.attention.reason} /> : null}
              <MetaText>{shortTime(session.updatedAt)}</MetaText>
            </>
          }
        />
      )}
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
  const load = useCallback(async (from: TandemeshClient) => {
    const [result, machineResult] = await Promise.all([
      from.agents(workspace.id),
      from.machines().catch(() => ({ items: [] as Machine[] })),
    ])
    setMachines(machineResult.items)
    // The assistant has a tab of its own.
    return result.items.filter((agent) => agent.role !== ASSISTANT_ROLE)
  }, [workspace.id])
  const state = useList<Agent>(client, load)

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
            leading={<AgentFace id={agent.id} />}
            onPress={() => router.navigate('AgentSessions', { id: agent.id, name: agent.name })}
            meta={<MetaText>{[agent.backend, machine?.name ?? t('agents.anyMachine')].join(' · ')}</MetaText>}
            trailing={<Icon as={ChevronRight} size={15} className="text-dim" />}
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
  const [client] = useState(() => new TandemeshClient(host, token))
  const load = useCallback(async (from: TandemeshClient) => (await from.groups(workspace.id)).items ?? [], [workspace.id])
  const state = useList<Group>(client, load)
  return (
    <ListView
      state={state}
      empty={t('groups.empty')}
      keyOf={(group) => group.id}
      render={(group) => (
        <Row
          title={group.name}
          leading={<Icon as={UsersRound} size={16} strokeWidth={1.8} className="text-muted" />}
          onPress={() => router.navigate('Group', { id: group.id, name: group.name })}
          meta={group.description ? <MetaText>{group.description}</MetaText> : undefined}
          trailing={<Icon as={ChevronRight} size={15} className="text-dim" />}
        />
      )}
    />
  )
}

/**
 * What waits on the signed-in person, across workspaces: the web's "Needs you".
 * Acting happens on the run, session or task itself.
 */
export function AttentionList() {
  const { host, token } = useSession()
  const { t } = useI18n()
  const router = useRouter()
  const { needsYou } = useBadges()
  const workspaceName = useWorkspaceName()
  const [client] = useState(() => new TandemeshClient(host, token))
  const load = useCallback(async (from: TandemeshClient) => (await from.attention()).items ?? [], [needsYou]) // eslint-disable-line react-hooks/exhaustive-deps
  const state = useList<AttentionItem>(client, load)
  return <>
    <ListView
      state={state}
      empty={t('attention.empty')}
      keyOf={item => `${item.reason}:${item.ref}`}
      render={item => (
        <Row title={item.title} onPress={() => {
          if (item.conversationId) router.navigate('Conversation', { id: item.conversationId })
          else if (item.terminalId) router.navigate('Terminal', { id: item.terminalId, workspaceId: item.workspaceId })
          else if (item.taskId) router.navigate('TaskDetail', { id: item.taskId, ...(item.reason === 'review' && { from: 'review' }) })
          else if (item.runId) router.navigate('RunDetail', { id: item.runId })
          else if (item.sessionId) router.navigate('SessionDetail', { id: item.sessionId })
        }} meta={<>
          <AttentionTag reason={item.reason} />
          <MetaText>{[item.note, workspaceName(item.workspaceId), shortTime(item.since)].filter(Boolean).join(' · ')}</MetaText>
        </>} />
      )}
    />
  </>
}

/**
 * The workspace a row belongs to, for lists that span workspaces; nothing when there is
 * only one, since then it says nothing.
 */
export function useWorkspaceName(): (id?: string) => string | undefined {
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
    ? formatTime(date)
    : formatDate(date)
}

const styles = StyleSheet.create({ list: { paddingBottom: 120 } })
