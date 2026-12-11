import { useEffect, useMemo, useState } from 'react'
import {
  ActivityIndicator,
  Linking,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native'
import { TandemeshClient, type Run, type Task, type TaskComment, type TaskPullRequest } from '../lib/api'
import { useRouter } from '../lib/RouterContext'
import { useTheme, type ThemeColors } from '../lib/theme'
import { useSession } from '../lib/SessionContext'
import { Button } from '../components/Button'
import { MetaText, Row } from '../components/Row'
import { shortTime } from '../components/WorkLists'
import { ExternalLink } from 'lucide-react-native'
import { StartRunSheet } from '../components/StartRunSheet'
import { StatusBadge, TaskStatusBadge, useStatusLabel } from '../components/Status'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useAgentName } from '../lib/useAgentName'

const STATUSES = ['open', 'in_progress', 'done']

export function TaskDetailScreen() {
  const { t } = useI18n()
  const statusLabel = useStatusLabel()
  const { params } = useRouter()
  const agentName = useAgentName()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])

  const id = params?.id ?? ''
  const { host, token } = useSession()
  const router = useRouter()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [task, setTask] = useState<Task | null>(null)
  const [runs, setRuns] = useState<Run[]>([])
  const [pullRequests, setPullRequests] = useState<TaskPullRequest[]>([])
  const [starting, setStarting] = useState(false)
  const [comments, setComments] = useState<TaskComment[]>([])
  const [commentBody, setCommentBody] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        const [detail, commentList, prs] = await Promise.all([
          client.task(id),
          client.comments(id),
          // Pull requests are extra: a plane without the integration still shows the task.
          client.taskPullRequests(id).catch(() => ({ items: [] as TaskPullRequest[] })),
        ])
        if (!cancelled) {
          setPullRequests(prs.items ?? [])
          setTask(detail.task)
          setRuns(detail.runs ?? [])
          setComments(commentList.items)
        }
      } catch (nextError) {
        if (!cancelled) setError(userFacingError(nextError, t))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void load()
    return () => {
      cancelled = true
    }
  }, [client, id, t])

  const updateStatus = async (status: string) => {
    if (!task) return
    setSaving(true)
    try {
      const updated = await client.patchTask(task.id, status)
      setTask(updated)
      setError('')
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setSaving(false)
    }
  }

  const sendComment = async () => {
    const body = commentBody.trim()
    if (!body) return
    setSaving(true)
    try {
      const comment = await client.addComment(id, body)
      setComments((current) => [...current, comment])
      setCommentBody('')
      setError('')
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setSaving(false)
    }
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

  return (
    <ScrollView style={styles.screen} contentContainerStyle={styles.content}>
      <Text style={styles.title}>{task.title || task.id}</Text>
      <View style={styles.metaRow}>
        <TaskStatusBadge status={task.status} />
        <Text style={styles.id}>{task.id}</Text>
      </View>
      <Button label={t('task.startAgent')} variant="primary" size="sm" onPress={() => setStarting(true)} style={styles.startButton} />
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

      <View style={styles.statusRow}>
        {STATUSES.map((status) => (
          <Button
            key={status}
            label={statusLabel(status)}
            size="sm"
            variant={task.status === status ? 'primary' : 'secondary'}
            disabled={saving}
            onPress={() => void updateStatus(status)}
          />
        ))}
      </View>

      {error ? <Text style={styles.error}>{error}</Text> : null}

      <Text style={styles.section}>{t('task.runs')}</Text>
      {runs.length === 0 ? (
        <Text style={styles.empty}>{t('task.noRuns')}</Text>
      ) : (
        <View style={styles.bleed}>
          {runs.map((run) => (
            <Row
              key={run.id}
              title={agentName(run.agentId) || run.id}
              meta={
                <>
                  <StatusBadge status={run.status} />
                  <MetaText>{shortTime(run.createdAt)}</MetaText>
                </>
              }
              onPress={() => router.navigate('RunDetail', { id: run.id })}
            />
          ))}
        </View>
      )}

      {pullRequests.length > 0 ? (
        <>
          <Text style={styles.section}>{t('task.pullRequests')}</Text>
          <View style={styles.bleed}>
            {pullRequests.map((pr) => (
              <Row
                key={pr.id}
                title={pr.title}
                meta={<MetaText>{`${pr.repo}#${pr.number} · ${pr.state}`}</MetaText>}
                trailing={<ExternalLink size={14} color={colors.faint} />}
                onPress={() => void Linking.openURL(pr.url)}
              />
            ))}
          </View>
        </>
      ) : null}

      <Text style={styles.section}>{t('task.comments')}</Text>
      {comments.length === 0 ? <Text style={styles.empty}>{t('task.noComments')}</Text> : null}
      {comments.map((comment) => (
        <View key={comment.id} style={styles.comment}>
          <Text style={styles.commentMeta}>{comment.author || t('common.unknown')}</Text>
          <Text style={styles.commentBody}>{comment.body}</Text>
        </View>
      ))}
      <TextInput
        value={commentBody}
        onChangeText={setCommentBody}
        placeholder={t('task.commentPlaceholder')}
        placeholderTextColor={colors.faint}
        multiline
        style={styles.input}
      />
      <Button
        label={t('task.sendComment')}
        variant="primary"
        size="sm"
        loading={saving}
        disabled={!commentBody.trim()}
        onPress={() => void sendComment()}
        style={styles.send}
      />
    </ScrollView>
  )
}

const makeStyles = (c: ThemeColors) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: c.bg },
  content: { padding: 20, paddingBottom: 40 },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg, padding: 24 },
  error: { color: c.err, fontSize: 12, marginTop: 12 },
  title: { color: c.fg, fontSize: 22, fontWeight: '600', lineHeight: 30 },
  metaRow: { flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 12 },
  id: { color: c.faint, fontSize: 11 },
  startButton: { alignSelf: 'flex-start', marginTop: 14 },
  statusRow: { flexDirection: 'row', flexWrap: 'wrap', gap: 8, marginTop: 16 },
  section: { color: c.fg, fontSize: 15, fontWeight: '600', marginTop: 28, marginBottom: 8 },
  empty: { color: c.muted, fontSize: 12 },
  // Rows run edge to edge past the page padding, as in the lists.
  bleed: { marginHorizontal: -20, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: c.line },
  comment: { paddingVertical: 10, borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: c.line },
  commentMeta: { color: c.faint, fontSize: 10.5, marginBottom: 4 },
  commentBody: { color: c.fgSoft, fontSize: 12, lineHeight: 18 },
  input: {
    marginTop: 8,
    minHeight: 76,
    borderRadius: 6,
    borderWidth: 1,
    borderColor: c.line2,
    backgroundColor: c.panel2,
    color: c.fg,
    paddingHorizontal: 12,
    paddingVertical: 10,
    fontSize: 13,
    textAlignVertical: 'top',
  },
  send: { marginTop: 10, alignSelf: 'flex-end' },
})
