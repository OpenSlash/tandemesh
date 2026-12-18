import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { ActivityIndicator, Linking, Pressable, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native'
import { ArrowDownUp, ChevronDown, ExternalLink } from 'lucide-react-native'
import {
  TandemeshClient,
  type Agent,
  type Group,
  type Run,
  type Task,
  type TaskCommit,
  type TaskNote,
  type TaskPullRequest,
} from '../lib/api'
import { useRouter } from '../lib/RouterContext'
import { useTheme, type ThemeColors } from '../lib/theme'
import { useSession } from '../lib/SessionContext'
import { loadPreference, savePreference } from '../lib/preferences'
import { Button } from '../components/Button'
import { Markdown, MONO } from '../components/Markdown'
import { OptionSheet } from '../components/OptionSheet'
import { StartRunSheet } from '../components/StartRunSheet'
import { TaskStatusBadge, useStatusLabel } from '../components/Status'
import { AssigneePanel } from '../components/Assignees'
import { TaskActivity, dateTime, type ActivityOrder } from '../components/TaskActivity'
import { TaskCommentBox } from '../components/TaskCommentBox'
import { isLocalTask, useSourceName } from '../components/TaskSource'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useAgentName } from '../lib/useAgentName'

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
  const styles = useMemo(() => makeStyles(colors), [colors])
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
  const [noteBody, setNoteBody] = useState('')
  const [order, setOrder] = useState<ActivityOrder>('asc')
  const [refreshKey, setRefreshKey] = useState(0)
  const [starting, setStarting] = useState(false)
  const [choosingStatus, setChoosingStatus] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)

  const reloadTask = useCallback(async () => {
    const detail = await client.task(id)
    setTask(detail.task)
    setRuns(detail.runs ?? [])
    return detail.task
  }, [client, id])

  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        const current = await reloadTask()
        if (cancelled) return
        client.markTaskRead(id).catch(() => {})
        // Everything beside the task itself is extra: a plane without one part still shows the rest.
        const workspace = current.workspaceId ?? ''
        const [prs, taskCommits, taskNotes, agentList, groupList, who] = await Promise.all([
          client.taskPullRequests(id).catch(() => ({ items: [] as TaskPullRequest[] })),
          client.taskCommits(id).catch(() => ({ items: [] as TaskCommit[] })),
          client.taskNotes(id).catch(() => ({ items: [] as TaskNote[] })),
          workspace ? client.agents(workspace).catch(() => ({ items: [] as Agent[] })) : { items: [] as Agent[] },
          workspace ? client.groups(workspace).catch(() => ({ items: [] as Group[] })) : { items: [] as Group[] },
          client.me().catch(() => ({ name: '', role: '' })),
        ])
        if (cancelled) return
        setPullRequests(prs.items ?? [])
        setCommits(taskCommits.items ?? [])
        setNotes(taskNotes.items ?? [])
        setAgents(agentList.items ?? [])
        setGroups(groupList.items ?? [])
        setMe(who.name)
      } catch (nextError) {
        if (!cancelled) setError(userFacingError(nextError, t))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void load()
    void loadPreference(ORDER_KEY).then((saved) => {
      if (!cancelled && (saved === 'asc' || saved === 'desc')) setOrder(saved)
    })
    return () => {
      cancelled = true
    }
  }, [client, id, reloadTask, t])

  // Runs come and go while agents work; the activity polls its own story.
  useEffect(() => {
    const timer = setInterval(() => void reloadTask().catch(() => {}), 5000)
    return () => clearInterval(timer)
  }, [reloadTask])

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
      <View style={styles.center}>
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }
  if (!task) {
    return (
      <View style={styles.center}>
        <Text style={styles.error}>{error || t('task.notFound')}</Text>
      </View>
    )
  }

  const local = isLocalTask(task)
  const groupName = (gid?: string) => groups.find((g) => g.id === gid)?.name ?? gid ?? ''
  const hasCodeHost = CODE_HOSTS.has(task.provider ?? '') || pullRequests.length > 0 || commits.length > 0
  const composer = <TaskCommentBox task={task} agents={agents} onSent={changed} />

  return (
    <ScrollView style={styles.screen} contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
      <Text style={styles.title} selectable>{task.title || task.id}</Text>
      <View style={styles.metaRow}>
        <Text style={styles.meta} numberOfLines={1}>
          {[sourceName(local ? 'local' : task.provider), task.workId].filter(Boolean).join(' · ')}
        </Text>
        <Pressable style={styles.statusPicker} onPress={() => setChoosingStatus(true)} disabled={saving} accessibilityLabel={t('common.status')}>
          <TaskStatusBadge status={task.status} />
          {saving ? <ActivityIndicator size="small" color={colors.muted} /> : <ChevronDown size={13} color={colors.muted} />}
        </Pressable>
        {task.url ? (
          <Pressable style={styles.sourceLink} onPress={() => void Linking.openURL(task.url!)} hitSlop={6}>
            <Text style={styles.link}>{t('common.source')}</Text>
            <ExternalLink size={12} color={colors.accent2} />
          </Pressable>
        ) : null}
      </View>

      <View style={styles.actions}>
        {task.readyToClose && task.status !== 'done' ? (
          <Button label={t('task.markDone')} variant="ghost" size="sm" onPress={() => void updateStatus('done')} />
        ) : null}
        <Button label={t('task.startAgent')} variant="primary" size="sm" onPress={() => setStarting(true)} />
      </View>
      {error ? <Text style={styles.error}>{error}</Text> : null}

      <Text style={styles.zone}>{t('task.zoneTask')}</Text>
      <Card title={t('common.description')} styles={styles}>
        {task.body ? <Markdown text={task.body} /> : <Text style={styles.empty}>{t('task.noDescription')}</Text>}
      </Card>

      <View style={[styles.card, styles.flush]}>
        <View style={styles.activityHead}>
          <Text style={styles.activityTitle}>{t('task.activity')}</Text>
          <View style={styles.activityTools}>
            <Text style={styles.faint}>{t('runs.count', { count: runs.length })}</Text>
            <Pressable style={styles.order} onPress={flipOrder} hitSlop={6} accessibilityLabel={t('task.activityOrderHint')}>
              <ArrowDownUp size={12} color={colors.muted} />
              <Text style={styles.faint}>{order === 'asc' ? t('task.oldestFirst') : t('task.newestFirst')}</Text>
            </Pressable>
          </View>
        </View>
        {order === 'desc' ? <View style={styles.composerTop}>{composer}</View> : null}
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
        {order === 'asc' ? <View style={styles.composerBottom}>{composer}</View> : null}
      </View>

      {hasCodeHost ? (
        <>
          <Text style={styles.zone}>{t('task.zoneWork')}</Text>
          <Card title={t('task.pullRequests')} count={pullRequests.length} styles={styles}>
            {pullRequests.length === 0 ? <Text style={styles.empty}>{t('task.noPullRequests')}</Text> : null}
            {pullRequests.map((pr) => (
              <LinkRow key={pr.id} lead={`#${pr.number}`} text={pr.title} tag={pr.state} onPress={() => void Linking.openURL(pr.url)} styles={styles} color={colors.muted} />
            ))}
          </Card>
          <Card title={t('task.commits')} count={commits.length} styles={styles}>
            {commits.length === 0 ? <Text style={styles.empty}>{t('task.noCommits')}</Text> : null}
            {commits.map((commit) => (
              <LinkRow key={commit.id} lead={commit.sha.slice(0, 8)} text={commit.message.split('\n')[0]} onPress={() => void Linking.openURL(commit.url)} styles={styles} color={colors.muted} />
            ))}
          </Card>
        </>
      ) : null}

      <Card title={t('meta.assignee')} styles={styles} spaced>
        <AssigneePanel task={task} me={me} agents={agents} groups={groups} onChanged={changed} />
      </Card>

      <Card title={t('task.teamNotes')} styles={styles}>
        <Text style={styles.hint}>{t('task.teamNotesHint')}</Text>
        {notes.length === 0 ? <Text style={styles.empty}>{t('task.noNotes')}</Text> : null}
        {notes.map((note) => (
          <View key={note.id} style={styles.note}>
            <Text style={styles.faint}>{`${note.author}  ${dateTime(note.createdAt)}`}</Text>
            <Markdown text={note.body} />
          </View>
        ))}
        <View style={styles.noteForm}>
          <TextInput
            value={noteBody}
            onChangeText={setNoteBody}
            placeholder={t('task.notePlaceholder')}
            placeholderTextColor={colors.faint}
            style={styles.noteInput}
            onSubmitEditing={() => void addNote()}
            returnKeyType="done"
          />
          <Button label={t('common.add')} variant="ghost" size="sm" disabled={!noteBody.trim()} onPress={() => void addNote()} />
        </View>
      </Card>

      <Card title={t('common.source')} styles={styles}>
        <Meta label={t('meta.provider')} value={sourceName(local ? 'local' : task.provider)} styles={styles} />
        {task.instanceName || task.instance ? <Meta label={t('meta.project')} value={task.instanceName || task.instance || ''} styles={styles} /> : null}
        {task.workType ? <Meta label={t('meta.type')} value={task.workType} styles={styles} /> : null}
        {task.workId ? <Meta label={t('meta.id')} value={task.workId} mono styles={styles} /> : null}
        {task.url && !local ? (
          <Pressable style={styles.sourceLink} onPress={() => void Linking.openURL(task.url!)}>
            <Text style={styles.link}>{t('task.openOn', { source: sourceName(task.provider) })}</Text>
            <ExternalLink size={12} color={colors.accent2} />
          </Pressable>
        ) : null}
      </Card>

      <Card title={t('task.info')} styles={styles}>
        <Meta
          label={t('meta.runs')}
          value={t('tasks.runsSummary', { succeeded: task.succeededRuns ?? 0, active: task.activeRuns ?? 0, failed: task.failedRuns ?? 0 })}
          styles={styles}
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
  )
}

type Styles = ReturnType<typeof makeStyles>

/** A titled box, as the web's rounded panels with a small uppercase heading. */
function Card({ title, count, spaced, styles, children }: { title: string; count?: number; spaced?: boolean; styles: Styles; children: ReactNode }) {
  return (
    <View style={styles.card}>
      <Text style={styles.cardTitle}>
        {title}
        {count !== undefined ? <Text style={styles.cardCount}>{`  ${count}`}</Text> : null}
      </Text>
      <View style={spaced ? styles.cardBodySpaced : styles.cardBody}>{children}</View>
    </View>
  )
}

function LinkRow({ lead, text, tag, onPress, styles, color }: { lead: string; text: string; tag?: string; onPress: () => void; styles: Styles; color: string }) {
  return (
    <Pressable style={({ pressed }) => [styles.linkRow, pressed && styles.pressed]} onPress={onPress}>
      <Text style={styles.linkLead}>{lead}</Text>
      <Text style={styles.linkText} numberOfLines={1}>{text}</Text>
      {tag ? <Text style={styles.tag}>{tag}</Text> : null}
      <ExternalLink size={12} color={color} />
    </Pressable>
  )
}

function Meta({ label, value, mono, styles }: { label: string; value: string; mono?: boolean; styles: Styles }) {
  return (
    <View style={styles.metaLine}>
      <Text style={styles.metaLabel}>{label}</Text>
      <Text style={[styles.metaValue, mono && styles.mono]} numberOfLines={1} selectable>{value}</Text>
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    screen: { flex: 1, backgroundColor: c.bg },
    content: { padding: 16, paddingBottom: 48, gap: 12 },
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg, padding: 24 },
    error: { color: c.err, fontSize: 12 },
    title: { color: c.fg, fontSize: 20, fontWeight: '600', lineHeight: 27 },
    metaRow: { flexDirection: 'row', alignItems: 'center', flexWrap: 'wrap', gap: 8, marginTop: -4 },
    meta: { color: c.muted, fontSize: 11.5, flexShrink: 1 },
    statusPicker: { flexDirection: 'row', alignItems: 'center', gap: 3 },
    sourceLink: { flexDirection: 'row', alignItems: 'center', gap: 4 },
    link: { color: c.accent2, fontSize: 12 },
    actions: { flexDirection: 'row', justifyContent: 'flex-end', gap: 8 },
    zone: { color: c.fgSoft, fontSize: 12, fontWeight: '600', marginTop: 8 },
    card: { borderRadius: 8, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 12 },
    flush: { padding: 0, overflow: 'hidden' },
    cardTitle: { color: c.muted, fontSize: 11, fontWeight: '500', letterSpacing: 0.6, textTransform: 'uppercase' },
    cardCount: { color: c.faint },
    cardBody: { marginTop: 8, gap: 6 },
    cardBodySpaced: { marginTop: 8 },
    empty: { color: c.muted, fontSize: 12 },
    hint: { color: c.faint, fontSize: 11, marginTop: -4 },
    faint: { color: c.faint, fontSize: 10.5 },
    activityHead: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      paddingHorizontal: 12,
      paddingVertical: 9,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: c.line,
      backgroundColor: c.panel2,
    },
    activityTitle: { color: c.fg, fontSize: 12, fontWeight: '500' },
    activityTools: { flexDirection: 'row', alignItems: 'center', gap: 10 },
    order: { flexDirection: 'row', alignItems: 'center', gap: 4 },
    composerTop: { borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: c.line },
    composerBottom: {},
    linkRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      paddingHorizontal: 8,
      paddingVertical: 7,
    },
    pressed: { backgroundColor: c.panel2 },
    linkLead: { color: c.muted, fontSize: 11, fontFamily: MONO },
    linkText: { color: c.fg, fontSize: 12.5, flex: 1, minWidth: 0 },
    tag: { color: c.muted, fontSize: 10, backgroundColor: c.panel2, borderRadius: 4, paddingHorizontal: 6, paddingVertical: 1, overflow: 'hidden' },
    note: { borderRadius: 6, borderWidth: 1, borderColor: c.line2, paddingHorizontal: 8, paddingVertical: 6, gap: 2 },
    noteForm: { flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 2 },
    noteInput: {
      flex: 1,
      height: 34,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      color: c.fg,
      fontSize: 13,
      paddingHorizontal: 10,
    },
    metaLine: { flexDirection: 'row', justifyContent: 'space-between', gap: 12 },
    metaLabel: { color: c.muted, fontSize: 12 },
    metaValue: { color: c.fgSoft, fontSize: 12, flexShrink: 1, textAlign: 'right' },
    mono: { fontFamily: MONO, fontSize: 11 },
  })
