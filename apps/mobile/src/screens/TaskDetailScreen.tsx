import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { ActivityIndicator, Linking, Pressable, ScrollView, View } from 'react-native'
import { ArrowDownUp, ChevronDown, ExternalLink } from 'lucide-react-native'
import {
  TandemeshClient,
  type Agent,
  type Group,
  type GroupRun,
  type Run,
  type Task,
  type TaskCommit,
  type TaskNote,
  type TaskPullRequest,
} from '../lib/api'
import { KeyboardSpace } from '../components/KeyboardSpace'
import { Icon } from '../components/ui/icon'
import { useRouter } from '../lib/RouterContext'
import { useTheme } from '../lib/theme'
import { useConnectivity, useSession } from '../lib/SessionContext'
import { loadPreference, savePreference } from '../lib/preferences'
import { Badge } from '../components/ui/badge'
import { Button } from '../components/ui/button'
import { Text } from '../components/ui/text'
import { Markdown } from '../components/Markdown'
import { OptionSheet } from '../components/ui/option-sheet'
import { TextField } from '../components/ui/text-field'
import { StartRunSheet } from '../components/StartRunSheet'
import { TaskStatusDot, useStatusLabel } from '../components/Status'
import { AssigneePanel } from '../components/Assignees'
import { TaskActivity, dateTime, type ActivityOrder } from '../components/TaskActivity'
import { TaskReview, awaitsReview } from '../components/TaskReview'
import { TaskCommentBox } from '../components/TaskCommentBox'
import { isLocalTask, useSourceName } from '../components/TaskSource'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useAgentName } from '../lib/useAgentName'
import { cn, readableWorkId, shortWorkId } from '../lib/utils'

const STATUSES = ['open', 'in_progress', 'done', 'cancelled']
const ORDER_KEY = 'tandemesh.task.activityOrder'
// Platforms whose tasks link pull requests and commits; others have none to show.
const CODE_HOSTS = new Set(['github', 'gitlab', 'gitea', 'gitee'])

/**
 * One task, laid out as the web's task page on a narrow screen: the task and
 * its activity, the work it produced, then who has it, notes and details.
 */
export function TaskDetailScreen() {
  const { t } = useI18n()
  const statusLabel = useStatusLabel()
  const sourceName = useSourceName()
  const agentName = useAgentName()
  const { colors } = useTheme()
  const router = useRouter()
  const id = router.params?.id ?? ''
  const { host, token } = useSession()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [task, setTask] = useState<Task | null>(null)
  const [runs, setRuns] = useState<Run[]>([])
  const [agents, setAgents] = useState<Agent[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [me, setMe] = useState('')
  const [pullRequests, setPullRequests] = useState<TaskPullRequest[]>([])
  const [commits, setCommits] = useState<TaskCommit[]>([])
  const [notes, setNotes] = useState<TaskNote[]>([])
  const [groupRun, setGroupRun] = useState<GroupRun | null>(null)
  const [openingChat, setOpeningChat] = useState(false)
  const [noteBody, setNoteBody] = useState('')
  const [order, setOrder] = useState<ActivityOrder>('asc')
  const [refreshKey, setRefreshKey] = useState(0)
  const [starting, setStarting] = useState(false)
  const [choosingStatus, setChoosingStatus] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)

  const { offline, reconnects } = useConnectivity()

  // The lead answers about its group's run; the chat opens like any other.
  const chatWithLead = async (groupRunId: string) => {
    setOpeningChat(true)
    try {
      const session = await client.chatWithLead(groupRunId)
      router.navigate('SessionDetail', { id: session.id })
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setOpeningChat(false)
    }
  }

  const reloadTask = useCallback(async (from = client) => {
    const detail = await from.task(id)
    setTask(detail.task)
    setRuns(detail.runs ?? [])
    return detail.task
  }, [client, id])

  useEffect(() => {
    let cancelled = false
    const load = async (from: TandemeshClient) => {
      const current = await reloadTask(from)
      if (cancelled) return
      if (from === client) client.markTaskRead(id).catch(() => {})
      // Everything beside the task itself is extra: a plane without one part still shows the rest.
      const workspace = current.workspaceId ?? ''
      const [prs, taskCommits, taskNotes, groupRuns, agentList, groupList, who] = await Promise.all([
        from.taskPullRequests(id).catch(() => ({ items: [] as TaskPullRequest[] })),
        from.taskCommits(id).catch(() => ({ items: [] as TaskCommit[] })),
        from.taskNotes(id).catch(() => ({ items: [] as TaskNote[] })),
        from.taskGroupRuns(id).catch(() => ({ items: [] as GroupRun[] })),
        workspace ? from.agents(workspace).catch(() => ({ items: [] as Agent[] })) : { items: [] as Agent[] },
        workspace ? from.groups(workspace).catch(() => ({ items: [] as Group[] })) : { items: [] as Group[] },
        from.me().catch(() => ({ name: '', role: '' })),
      ])
      if (cancelled) return
      setPullRequests(prs.items ?? [])
      setCommits(taskCommits.items ?? [])
      setNotes(taskNotes.items ?? [])
      setGroupRun(groupRuns.items?.[0] ?? null)
      setAgents(agentList.items ?? [])
      setGroups(groupList.items ?? [])
      setMe(who.name)
      setError('')
      setLoading(false)
    }
    void load(client.saved).catch(() => {
      // Nothing kept: the plane's answer comes first.
    })
    void load(client).catch((nextError) => {
      if (cancelled) return
      setError(userFacingError(nextError, t))
      setLoading(false)
    })
    void loadPreference(ORDER_KEY).then((saved) => {
      if (!cancelled && (saved === 'asc' || saved === 'desc')) setOrder(saved)
    })
    return () => {
      cancelled = true
    }
  }, [client, id, reloadTask, t, reconnects])

  // Runs come and go while agents work; the activity polls its own story.
  // A group run started elsewhere moves the lead chat to it.
  useEffect(() => {
    const timer = setInterval(() => {
      void reloadTask().catch(() => {})
      void client.taskGroupRuns(id).then((groupRuns) => setGroupRun(groupRuns.items?.[0] ?? null), () => {})
    }, 5000)
    return () => clearInterval(timer)
  }, [reloadTask, client, id])

  const changed = () => {
    setRefreshKey((key) => key + 1)
    void reloadTask().catch(() => {})
  }

  const updateStatus = async (status: string) => {
    if (!task || status === task.status) return
    setSaving(true)
    try {
      setTask(await client.patchTask(task.id, status))
      setRefreshKey((key) => key + 1)
      setError('')
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setSaving(false)
    }
  }

  const addNote = async () => {
    const body = noteBody.trim()
    if (!body) return
    try {
      const note = await client.addTaskNote(id, body)
      setNotes((current) => [...current, note])
      setNoteBody('')
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    }
  }

  const flipOrder = () => {
    const next = order === 'asc' ? 'desc' : 'asc'
    setOrder(next)
    void savePreference(ORDER_KEY, next)
  }

  if (loading) {
    return (
      <View className="flex-1 items-center justify-center p-6 bg-bg">
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }
  if (!task) {
    return (
      <View className="flex-1 items-center justify-center p-6 bg-bg">
        <Text className="text-err text-sm">{error || t('task.notFound')}</Text>
      </View>
    )
  }

  const local = isLocalTask(task)
  const groupName = (gid?: string) => groups.find((g) => g.id === gid)?.name ?? gid ?? ''
  const hasCodeHost = CODE_HOSTS.has(task.provider ?? '') || pullRequests.length > 0 || commits.length > 0
  const composer = <TaskCommentBox task={task} agents={agents} onSent={changed} />

  return (
    <KeyboardSpace className="flex-1 bg-bg" iosAdjusts>
      <ScrollView className="flex-1" contentContainerClassName="p-4 pb-12 gap-3" keyboardShouldPersistTaps="handled" automaticallyAdjustKeyboardInsets>
        <Text className="text-fg text-xl font-semibold leading-[25px]" selectable>{task.title || task.id}</Text>
        <View className="flex-row items-center flex-wrap gap-2 -mt-1">
          <Text className="shrink text-muted text-xs" numberOfLines={1}>
            {[sourceName(local ? 'local' : task.provider), shortWorkId(task.workId)].filter(Boolean).join(' · ')}
          </Text>
          <Button
            online
            size="sm"
            loading={saving}
            onPress={() => setChoosingStatus(true)}
            accessibilityLabel={`${t('common.status')}, ${statusLabel(task.status)}`}
          >
            {saving ? null : <TaskStatusDot status={task.status} />}
            <Text>{statusLabel(task.status)}</Text>
            <Icon as={ChevronDown} size={13} className="text-muted" />
          </Button>
          {task.url ? (
            <Pressable className="flex-row items-center gap-1" onPress={() => void Linking.openURL(task.url!)} hitSlop={6}>
              <Text className="text-accent2 text-sm">{t('common.source')}</Text>
              <Icon as={ExternalLink} size={12} className="text-accent2" />
            </Pressable>
          ) : null}
        </View>

        <View className="flex-row justify-end gap-2">
          {task.readyToClose && !awaitsReview(task) && task.status !== 'done' ? (
            <Button online size="sm" onPress={() => void updateStatus('done')}><Text>{t('task.markDone')}</Text></Button>
          ) : null}
          <Button online variant="primary" size="sm" onPress={() => setStarting(true)}><Text>{t('task.startAgent')}</Text></Button>
        </View>
        {error && !offline ? <Text className="text-err text-sm">{error}</Text> : null}
        <TaskReview task={task} runs={runs} onDone={() => {
          changed()
          // Opened from the list of what waits, a review leads back to the next one.
          if (router.params?.from === 'review') router.back()
        }} />

        <Text className="mt-2 text-fg-soft text-sm font-semibold">{t('task.zoneTask')}</Text>
        <Card title={t('common.description')}>
          {task.body ? <Markdown text={task.body} /> : <Text className="text-muted text-sm">{t('task.noDescription')}</Text>}
        </Card>

        <View className="rounded-lg border border-line bg-panel p-0 overflow-hidden">
          <View className="flex-row items-center justify-between px-3 py-[9px] border-b-hairline border-b-line bg-panel2">
            <Text className="text-fg text-sm font-medium">{t('task.activity')}</Text>
            <View className="flex-row items-center gap-2.5">
              <Text className="text-dim text-xs">{t('runs.count', { count: runs.length })}</Text>
              <Pressable className="flex-row items-center gap-1" onPress={flipOrder} hitSlop={6} accessibilityLabel={t('task.activityOrderHint')}>
                <Icon as={ArrowDownUp} size={12} className="text-muted" />
                <Text className="text-dim text-xs">{order === 'asc' ? t('task.oldestFirst') : t('task.newestFirst')}</Text>
              </Pressable>
            </View>
          </View>
          {order === 'desc' ? <View className="border-b-hairline border-b-line">{composer}</View> : null}
          <TaskActivity
            taskId={task.id}
            runs={runs}
            provider={local ? undefined : task.provider}
            order={order}
            me={me}
            agentName={agentName}
            groupName={groupName}
            refreshKey={refreshKey}
            onOpenRun={(runId) => router.navigate('RunDetail', { id: runId })}
            onOpenDiff={(runId) => router.navigate('Diff', { id: runId })}
          />
          {order === 'asc' ? composer : null}
        </View>

        {hasCodeHost ? (
          <>
            <Text className="mt-2 text-fg-soft text-sm font-semibold">{t('task.zoneWork')}</Text>
            <Card title={t('task.pullRequests')} count={pullRequests.length}>
              {pullRequests.length === 0 ? <Text className="text-muted text-sm">{t('task.noPullRequests')}</Text> : null}
              {pullRequests.map((pr) => (
                <LinkRow key={pr.id} lead={`#${pr.number}`} text={pr.title} tag={pr.state} onPress={() => void Linking.openURL(pr.url)} color={colors.muted} />
              ))}
            </Card>
            <Card title={t('task.commits')} count={commits.length}>
              {commits.length === 0 ? <Text className="text-muted text-sm">{t('task.noCommits')}</Text> : null}
              {commits.map((commit) => (
                <LinkRow key={commit.id} lead={commit.sha.slice(0, 8)} text={commit.message.split('\n')[0]} onPress={() => void Linking.openURL(commit.url)} color={colors.muted} />
              ))}
            </Card>
          </>
        ) : null}

        <Card title={t('meta.assignee')} spaced>
          <AssigneePanel task={task} me={me} agents={agents} groups={groups} onChanged={changed} />
          {groupRun ? (
            <Button online size="sm" disabled={openingChat} onPress={() => void chatWithLead(groupRun.id)}>
              <Text>{t('task.chatLead')}</Text>
            </Button>
          ) : null}
        </Card>

        <Card title={t('task.teamNotes')}>
          <Text className="-mt-1 text-dim text-xs">{t('task.teamNotesHint')}</Text>
          {notes.length === 0 ? <Text className="text-muted text-sm">{t('task.noNotes')}</Text> : null}
          {notes.map((note) => (
            <View key={note.id} className="rounded-md border border-line2 px-2 py-1.5 gap-0.5">
              <Text className="text-dim text-xs">{`${note.author}  ${dateTime(note.createdAt)}`}</Text>
              <Markdown text={note.body} />
            </View>
          ))}
          <View className="flex-row items-center gap-2 mt-0.5">
            <TextField
              value={noteBody}
              onChangeText={setNoteBody}
              placeholder={t('task.notePlaceholder')}
              containerClassName="flex-1"
              onSubmitEditing={() => void addNote()}
              returnKeyType="done"
            />
            <Button online disabled={!noteBody.trim()} onPress={() => void addNote()}><Text>{t('common.add')}</Text></Button>
          </View>
        </Card>

        <Card title={t('task.info')}>
          <Meta label={t('meta.provider')} value={sourceName(local ? 'local' : task.provider)} />
          {task.instanceName || task.instance ? <Meta label={t('meta.project')} value={task.instanceName || task.instance || ''} /> : null}
          {task.workType ? <Meta label={t('meta.type')} value={task.workType} /> : null}
          {readableWorkId(task.workId) ? <Meta label={t('meta.id')} value={readableWorkId(task.workId)} mono /> : null}
          <Meta
            label={t('meta.runs')}
            value={t('tasks.runsSummary', { succeeded: task.succeededRuns ?? 0, active: task.activeRuns ?? 0, failed: task.failedRuns ?? 0 })}
          />
        </Card>

        {starting ? (
          <StartRunSheet
            taskId={task.id}
            defaultAgentId={task.assigneeAgentId}
            onClose={() => setStarting(false)}
            onStarted={(run) => {
              setStarting(false)
              setRuns((current) => [run, ...current])
              router.navigate('RunDetail', { id: run.id })
            }}
          />
        ) : null}
        {choosingStatus ? (
          <OptionSheet
            title={t('common.status')}
            onClose={() => setChoosingStatus(false)}
            onPick={(status) => {
              setChoosingStatus(false)
              void updateStatus(status)
            }}
            groups={[{ options: STATUSES.map((status) => ({ key: status, label: statusLabel(status), selected: task.status === status })) }]}
          />
        ) : null}
      </ScrollView>
    </KeyboardSpace>
  )
}


/** A titled box, as the web's rounded panels with a small uppercase heading. */
function Card({ title, count, spaced, children }: { title: string; count?: number; spaced?: boolean; children: ReactNode }) {
  return (
    <View className="rounded-lg border border-line p-3 bg-panel">
      <Text className="text-muted text-xs font-medium tracking-[0.6px] uppercase">
        {title}
        {count !== undefined ? <Text className="text-dim text-xs">{`  ${count}`}</Text> : null}
      </Text>
      <View className={spaced ? 'mt-2' : 'mt-2 gap-1.5'}>{children}</View>
    </View>
  )
}

function LinkRow({ lead, text, tag, onPress, color }: { lead: string; text: string; tag?: string; onPress: () => void; color: string }) {
  return (
    <Pressable className="flex-row items-center rounded-md border border-line2 px-2 py-[7px] gap-2 active:bg-panel2" onPress={onPress}>
      <Text className="font-mono text-xs text-muted">{lead}</Text>
      <Text className="flex-1 min-w-0 text-fg text-sm" numberOfLines={1}>{text}</Text>
      {tag ? <Badge>{tag}</Badge> : null}
      <ExternalLink size={12} color={color} />
    </Pressable>
  )
}

function Meta({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <View className="flex-row justify-between gap-3">
      <Text className="text-muted text-sm">{label}</Text>
      <Text className={cn('shrink text-right text-sm text-fg-soft', mono && 'font-mono text-xs')} numberOfLines={1} selectable>{value}</Text>
    </View>
  )
}
