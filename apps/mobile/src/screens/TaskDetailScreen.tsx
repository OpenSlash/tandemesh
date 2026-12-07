import { useEffect, useMemo, useState } from 'react'
import {
  ActivityIndicator,
  Linking,
  Pressable,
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
import { StartRunSheet } from '../components/StartRunSheet'
import { StatusBadge, TaskStatusBadge, useStatusLabel } from '../components/Status'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'

const STATUSES = ['open', 'in_progress', 'done']

export function TaskDetailScreen() {
  const { t } = useI18n()
  const statusLabel = useStatusLabel()
  const { params } = useRouter()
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
        runs.map((run) => (
          <Pressable
            key={run.id}
            style={styles.run}
            onPress={() => router.navigate('RunDetail', { id: run.id })}
          >
            <StatusBadge status={run.status} />
            <Text style={styles.runMeta}>{run.agentId || run.id}</Text>
          </Pressable>
        ))
      )}

      {pullRequests.length > 0 ? (
        <>
          <Text style={styles.section}>{t('task.pullRequests')}</Text>
          {pullRequests.map((pr) => (
            <Pressable key={pr.id} style={styles.run} onPress={() => void Linking.openURL(pr.url)}>
              <Text style={styles.prTitle} numberOfLines={2}>{pr.title}</Text>
              <Text style={styles.runMeta}>
                {pr.repo}#{pr.number} · {pr.state}
              </Text>
            </Pressable>
          ))}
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
  run: { borderRadius: 8, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 12, marginBottom: 8 },
  runMeta: { color: c.muted, fontSize: 11, marginTop: 4 },
  prTitle: { color: c.fg, fontSize: 13 },
  comment: { borderRadius: 8, backgroundColor: c.panel, padding: 12, marginBottom: 8 },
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
