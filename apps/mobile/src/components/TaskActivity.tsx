import { useEffect, useMemo, useState } from 'react'
import { Pressable, StyleSheet, Text, View } from 'react-native'
import { ChevronDown, ChevronRight, FileDiff } from 'lucide-react-native'
import { TandemeshClient, type ExternalComment, type Run, type TaskActivityItem } from '../lib/api'
import { formatDate, formatTime, useI18n, type TranslationKey } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useTheme, type ThemeColors } from '../lib/theme'
import { Markdown, MONO } from './Markdown'
import { StatusBadge, useStatusLabel } from './Status'
import { useSourceName } from './TaskSource'

const DONE = ['succeeded', 'failed', 'cancelled']
const POLL_MS = 5000

// What is worth a line of its own, as on the web. How a run began and ended is on the run.
const NOTED = new Set([
  'task.imported', 'task.status', 'task.assignee', 'task.dispatch', 'task.note', 'task.gate.created', 'task.gate.resolved',
  'task.dispatch.completed', 'task.promoted', 'run.error', 'run.lease_expired', 'run.interrupted', 'run.resumed',
  'run.retry_scheduled',
  'approval.requested',
])

type Named = (id?: string) => string
type T = (key: TranslationKey, params?: Record<string, string | number>) => string

/** A comment, said in Tandemesh or on the task's platform. */
type Said = { author: string; body: string; ts: string; provider?: string; outbound?: boolean }

type Row =
  | { at: number; kind: 'event'; event: TaskActivityItem }
  | { at: number; kind: 'run'; run: Run }
  | { at: number; kind: 'comment'; comment: Said }

export type ActivityOrder = 'asc' | 'desc'

/** Date and time as the web's formatDateTime shows them. */
export function dateTime(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return `${formatDate(date, { month: 'short', day: 'numeric' })} ${formatTime(date, { hour: '2-digit', minute: '2-digit' })}`
}

/**
 * A task's story, as the web's TaskActivity tells it: what people said here
 * and on its platform, what they decided, and what each run did, in the order
 * chosen.
 */
export function TaskActivity({ taskId, runs, provider, order, me, agentName, groupName, refreshKey, onOpenRun, onOpenDiff }: {
  taskId: string
  runs: Run[]
  /** The task's platform; its comments join the story. Unset for a local task. */
  provider?: string
  order: ActivityOrder
  me: string
  agentName: Named
  groupName: Named
  /** Changes when something new was said, to read the story again at once. */
  refreshKey: number
  onOpenRun: (id: string) => void
  onOpenDiff: (id: string) => void
}) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const { host, token } = useSession()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [items, setItems] = useState<TaskActivityItem[] | null>(null)
  const [platform, setPlatform] = useState<ExternalComment[]>([])

  useEffect(() => {
    let cancelled = false
    const load = () => {
      client.taskActivity(taskId).then((r) => !cancelled && setItems(r.items ?? [])).catch(() => !cancelled && setItems((v) => v ?? []))
      if (provider) {
        // A platform that cannot list comments still leaves the rest of the story.
        client.platformComments(taskId).then((r) => !cancelled && setPlatform(r.items ?? [])).catch(() => {})
      }
    }
    load()
    const timer = setInterval(load, POLL_MS)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [client, taskId, provider, refreshKey])

  if (items === null) return null
  const events = items.filter((item) => NOTED.has(item.type))
  const newest = runs.reduce<Run | undefined>((a, b) => (a && a.createdAt > b.createdAt ? a : b), undefined)
  // Starting an agent and its dispatch finishing are what the run's own row
  // shows; the row names who started it instead of a line of its own.
  const runIds = new Set(runs.map((run) => run.id))
  const startedBy = new Map<string, string>()
  const dispatchRun = new Map<string, string>()
  for (const e of events) {
    const runId = String(e.payload?.runId ?? '')
    if (e.type === 'task.dispatch' && runIds.has(runId)) {
      startedBy.set(runId, e.actor ?? '')
      dispatchRun.set(String(e.payload?.dispatchId ?? ''), runId)
    }
  }
  const onARun = (e: TaskActivityItem) =>
    (e.type === 'task.dispatch' && runIds.has(String(e.payload?.runId ?? ''))) ||
    (e.type === 'task.dispatch.completed' && dispatchRun.has(String(e.payload?.dispatchId ?? '')))
  const rows: Row[] = [
    ...events.filter((e) => !e.runId && !onARun(e)).map((event): Row => ({ at: Date.parse(event.ts), kind: 'event', event })),
    ...runs.map((run): Row => ({ at: Date.parse(run.createdAt), kind: 'run', run })),
    ...items
      .filter((item) => item.type === 'task.comment')
      .map((item): Row => ({
        at: Date.parse(item.ts),
        kind: 'comment',
        comment: { author: String(item.payload?.author ?? item.actor ?? ''), body: String(item.payload?.body ?? ''), ts: item.ts },
      })),
    ...platform.map((c): Row => ({
      at: Date.parse(c.createdAt),
      kind: 'comment',
      comment: { author: c.author, body: c.body, ts: c.createdAt, provider: c.provider, outbound: c.direction === 'outbound' },
    })),
  ].sort((a, b) => (order === 'asc' ? a.at - b.at : b.at - a.at))

  if (rows.length === 0) return <Text style={styles.empty}>{t('task.activityEmpty')}</Text>
  return (
    <View>
      {rows.map((row, i) =>
        row.kind === 'run' ? (
          <RunEntry
            key={row.run.id}
            run={row.run}
            me={me}
            agentName={agentName}
            groupName={groupName}
            events={events.filter((e) => e.runId === row.run.id)}
            startedBy={startedBy.get(row.run.id)}
            startOpen={row.run.id === newest?.id || !DONE.includes(row.run.status)}
            onOpenRun={onOpenRun}
            onOpenDiff={onOpenDiff}
          />
        ) : row.kind === 'comment' ? (
          <CommentEntry key={`comment-${row.comment.ts}-${i}`} comment={row.comment} me={me} />
        ) : (
          <View key={`${row.event.type}-${row.event.ts}-${i}`} style={styles.entry}>
            <EventLine item={row.event} me={me} agentName={agentName} groupName={groupName} />
          </View>
        ),
      )}
    </View>
  )
}

/** One comment: who said it, where, and what. */
function CommentEntry({ comment, me }: { comment: Said; me: string }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const sourceName = useSourceName()
  // Comments kept here before they carried a name say "human"; all are yours.
  const yours = comment.outbound || (!comment.provider && (comment.author === 'human' || comment.author === me))
  return (
    <View style={styles.entry}>
      <View style={styles.head}>
        <Text style={styles.author} numberOfLines={1}>{yours ? t('task.commentByYou') : comment.author || '—'}</Text>
        {comment.provider ? <Text style={styles.chip}>{sourceName(comment.provider)}</Text> : null}
        <Text style={styles.time}>{dateTime(comment.ts)}</Text>
      </View>
      <View style={styles.said}>
        <Markdown text={comment.body} />
      </View>
    </View>
  )
}

function EventLine({ item, me, agentName, groupName }: { item: TaskActivityItem; me: string; agentName: Named; groupName: Named }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const statusLabel = useStatusLabel()
  const sourceName = useSourceName()
  // Older entries name the user "human"; all of them are you.
  const yours = item.actor === 'human' || item.actor === 'me' || (Boolean(me) && item.actor === me)
  const who = item.agentId ? agentName(item.agentId) : yours ? t('task.commentByYou') : item.actor
  const detail =
    item.type === 'task.assignee'
      ? assigneeText(item, t, agentName, groupName, sourceName)
      : eventText(item, t, agentName, statusLabel)
  return (
    <Text style={styles.event}>
      <Text style={styles.eventTime}>{dateTime(item.ts)}  </Text>
      {labelOr(t, `act.${item.type}`, item.type)}
      {who ? <Text style={styles.eventWho}>{`  ${who}`}</Text> : null}
      {detail ? <Text style={styles.eventDetail}>{`  ${detail}`}</Text> : null}
    </Text>
  )
}

/** One run: what the agent answered, with the steps it took folded away. */
function RunEntry({ run, me, agentName, groupName, events, startOpen, startedBy, onOpenRun, onOpenDiff }: {
  run: Run
  me: string
  agentName: Named
  groupName: Named
  events: TaskActivityItem[]
  startOpen: boolean
  startedBy?: string
  onOpenRun: (id: string) => void
  onOpenDiff: (id: string) => void
}) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const { host, token } = useSession()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [chosen, setChosen] = useState<boolean>()
  const [stepsOpen, setStepsOpen] = useState(false)
  const [blocks, setBlocks] = useState<{ kind: string; text: string; seq: number }[] | null>(null)
  const open = chosen ?? startOpen
  const finished = DONE.includes(run.status)
  const stat = run.diffStat

  useEffect(() => {
    if (!open) return
    let cancelled = false
    const load = () => client.runTranscript(run.id).then((r) => !cancelled && setBlocks(r.items ?? [])).catch(() => {})
    void load()
    // A running run's answer grows; a finished one's is read once.
    const timer = finished ? undefined : setInterval(load, 3000)
    return () => {
      cancelled = true
      if (timer) clearInterval(timer)
    }
  }, [client, run.id, open, finished])

  const items = blocks ?? []
  const answer = items.filter((b) => b.kind.startsWith('message')).map((b) => b.text).join('').trim()
  const thoughts = items.filter((b) => b.kind === 'thought').map((b) => b.text).join('\n\n').trim()
  const tools = items.filter((b) => b.kind === 'tool')
  const Chevron = open ? ChevronDown : ChevronRight
  const starter = startedBy === 'me' || startedBy === 'human' || (Boolean(me) && startedBy === me) ? t('task.commentByYou') : startedBy

  return (
    <View style={styles.entry}>
      <View style={styles.runHead}>
        <Pressable style={styles.runToggle} onPress={() => setChosen(!open)} accessibilityState={{ expanded: open }}>
          <Chevron size={14} color={colors.muted} />
          <Text style={styles.runAgent} numberOfLines={1}>{agentName(run.agentId) || run.id}</Text>
          {run.variantLabel ? <Text style={styles.variant}>{run.variantLabel}</Text> : null}
          <Text style={styles.time}>{dateTime(run.createdAt)}</Text>
        </Pressable>
        <StatusBadge status={run.status} />
      </View>
      <View style={styles.runMeta}>
        {starter ? <Text style={styles.time} numberOfLines={1}>{t('task.startedBy', { who: starter })}</Text> : null}
        {stat ? (
          <Pressable style={styles.diff} onPress={() => onOpenDiff(run.id)} accessibilityLabel={t('diff.view')}>
            <FileDiff size={12} color={colors.muted} />
            <Text style={styles.diffText}>{t('diff.files', { count: stat.files })}</Text>
            <Text style={[styles.diffText, { color: colors.ok }]}>+{stat.additions}</Text>
            <Text style={[styles.diffText, { color: colors.err }]}>−{stat.deletions}</Text>
          </Pressable>
        ) : null}
        <Pressable onPress={() => onOpenRun(run.id)} hitSlop={6}>
          <Text style={styles.link}>{t('task.openRun')}</Text>
        </Pressable>
      </View>
      {open ? (
        <View style={styles.runBody}>
          {events.map((e, i) => <EventLine key={i} item={e} me={me} agentName={agentName} groupName={groupName} />)}
          {run.errorMessage ? <Text style={styles.runError}>{run.errorMessage}</Text> : null}
          {tools.length > 0 || thoughts ? (
            <View>
              <Pressable style={styles.steps} onPress={() => setStepsOpen(!stepsOpen)} accessibilityState={{ expanded: stepsOpen }}>
                {stepsOpen ? <ChevronDown size={12} color={colors.muted} /> : <ChevronRight size={12} color={colors.muted} />}
                <Text style={styles.stepsText}>{t('task.steps', { count: tools.length })}</Text>
              </Pressable>
              {stepsOpen ? (
                <View style={styles.stepList}>
                  {tools.map((b) => <Text key={b.seq} style={styles.tool} numberOfLines={1}>{b.text}</Text>)}
                  {thoughts ? <Markdown text={thoughts} color={colors.muted} /> : null}
                </View>
              ) : null}
            </View>
          ) : null}
          {answer ? (
            <Markdown text={answer} />
          ) : blocks && !run.errorMessage ? (
            <Text style={styles.noAnswer}>{t('task.noAnswer')}</Text>
          ) : null}
        </View>
      ) : null}
    </View>
  )
}

// labelOr is the translation under key, or fallback where there is none.
function labelOr(t: T, key: string, fallback: string): string {
  const label = t(key as TranslationKey)
  return label === key ? fallback : label
}

/** Who a task went to, and by what: a person, a rule, an automation or the platform. */
function assigneeText(item: TaskActivityItem, t: T, agentName: Named, groupName: Named, sourceName: (s?: string) => string): string {
  const p = item.payload ?? {}
  const agent = String(p.agentId ?? '')
  const group = String(p.groupId ?? '')
  const member = String(p.memberId ?? '')
  const login = String(p.assignee ?? '')
  const to = agent
    ? agentName(agent)
    : group
      ? groupName(group)
      : member === 'me'
        ? t('task.commentByYou')
        : login || member || t('act.unassigned')
  const name = String(p.viaName ?? '')
  const via =
    p.via === 'platform'
      ? `${t('act.viaPlatform')} ${sourceName(String(p.provider ?? ''))}`
      : p.via === 'rule'
        ? t('act.viaRule', { name })
        : p.via === 'automation'
          ? t('act.viaAutomation', { name })
          : ''
  return `→ ${to}${via ? `  ${via}` : ''}`
}

function eventText(item: TaskActivityItem, t: T, agentName: Named, statusLabel: (s: string) => string): string {
  const p = item.payload ?? {}
  switch (item.type) {
    case 'task.status':
      return `${statusLabel(String(p.from ?? ''))} → ${statusLabel(String(p.to ?? ''))}`
    case 'task.note':
      return String(p.body ?? '')
    case 'task.dispatch':
      return t('task.actDispatched', { agent: agentName(String(p.agent ?? 'agent')) })
    case 'task.imported':
      return t('task.actImported', { provider: String(p.provider ?? 'source') })
    case 'approval.requested':
      return t('task.actNeedsApproval', { tool: String(p.tool ?? 'tool') })
    case 'run.error':
      return `${String(p.code ?? '')} ${String(p.message ?? '')}`.trim()
    case 'run.lease_expired':
    case 'run.interrupted':
      if (p.failed) return t('act.gaveUp')
      return p.reason === 'agent_idle' ? t('act.agentIdle') : ''
    case 'run.retry_scheduled':
      return t('act.retryAt', { time: formatTime(String(p.at ?? ''), { hour: '2-digit', minute: '2-digit' }) })
    case 'task.gate.created':
      return String(p.question ?? '').split('\n')[0]
    case 'task.gate.resolved':
      return String(p.resolution ?? '').split('\n')[0]
    default:
      return ''
  }
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    empty: { color: c.muted, fontSize: 12, textAlign: 'center', paddingVertical: 24 },
    entry: { paddingHorizontal: 12, paddingVertical: 10, borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: c.line },
    head: { flexDirection: 'row', alignItems: 'center', gap: 8 },
    author: { color: c.fgSoft, fontSize: 11, fontWeight: '600', flexShrink: 1 },
    chip: { color: c.muted, fontSize: 10, backgroundColor: c.panel2, borderRadius: 4, paddingHorizontal: 6, paddingVertical: 1, overflow: 'hidden' },
    time: { color: c.faint, fontSize: 10.5, flexShrink: 1 },
    said: { marginTop: 4 },
    event: { color: c.muted, fontSize: 12, lineHeight: 18 },
    eventTime: { color: c.faint, fontSize: 10.5 },
    eventWho: { color: c.fgSoft },
    eventDetail: { color: c.fgSoft },
    runHead: { flexDirection: 'row', alignItems: 'center', gap: 8 },
    runToggle: { flex: 1, minWidth: 0, flexDirection: 'row', alignItems: 'center', gap: 6 },
    runAgent: { color: c.fg, fontSize: 13, fontWeight: '600', flexShrink: 1 },
    variant: { color: c.accent2, fontSize: 10, backgroundColor: c.panel2, borderRadius: 4, paddingHorizontal: 6, paddingVertical: 1, overflow: 'hidden' },
    runMeta: { flexDirection: 'row', alignItems: 'center', flexWrap: 'wrap', gap: 10, marginTop: 4, paddingLeft: 20 },
    diff: { flexDirection: 'row', alignItems: 'center', gap: 4 },
    diffText: { color: c.muted, fontSize: 10.5 },
    link: { color: c.accent2, fontSize: 11 },
    runBody: { marginTop: 8, paddingLeft: 20, gap: 8 },
    runError: { color: c.err, fontSize: 12 },
    steps: { flexDirection: 'row', alignItems: 'center', gap: 4 },
    stepsText: { color: c.muted, fontSize: 11 },
    stepList: { marginTop: 4, paddingLeft: 16, gap: 2 },
    tool: { color: c.muted, fontSize: 10.5, fontFamily: MONO },
    noAnswer: { color: c.muted, fontSize: 12 },
  })
