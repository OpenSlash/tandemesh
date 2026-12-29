import { useState } from 'react'
import { View } from 'react-native'
import { TandemeshClient, type Run, type Task } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useSession } from '../lib/SessionContext'
import { useAgentName } from '../lib/useAgentName'
import { useBadges } from '../lib/useBadges'
import { TaskExecutionBadge } from './Status'
import { Button } from './ui/button'
import { Text } from './ui/text'
import { TextField } from './ui/text-field'

/** Whether a person has to accept the task's work. A group's work that could not be pushed is finished all the same. */
export function awaitsReview(task: Task): boolean {
  // Work the agent skipped or handed back is the person's to close or send back too.
  const state = task.execution?.state
  return state === 'to_review' || state === 'skipped' || task.execution?.reason === 'handed_back' || task.execution?.reason === 'unpublished'
}

/**
 * Work that ended well and waits for a person, as the web's TaskReview: see
 * what changed, then close the task or say what to change, which its agent
 * takes on in the same session.
 */
export function TaskReview({ task, runs, onDone }: { task: Task; runs: Run[]; onDone: () => void }) {
  const { t } = useI18n()
  const { host, token } = useSession()
  const [client] = useState(() => new TandemeshClient(host, token))
  const router = useRouter()
  const agentName = useAgentName()
  const { refresh } = useBadges()
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState<'' | 'accept' | 'sendBack'>('')
  const [error, setError] = useState('')
  if (!awaitsReview(task)) return null

  const changes = runs
    .filter((run) => run.status === 'succeeded' && run.diffStat)
    .sort((a, b) => b.createdAt.localeCompare(a.createdAt))
  const changed = changes[0]
  // What to change goes back to a member who made the changes, not to a group's lead who summed them up.
  const made = (task.assigneeGroupId && changes.find((run) => run.role === 'implementer')) || changed
  const worker = made?.agentId || task.assigneeAgentId || task.execution?.agentId || ''
  const text = note.trim()

  const act = async (key: 'accept' | 'sendBack', action: () => Promise<unknown>) => {
    setBusy(key)
    setError('')
    try {
      await action()
      setNote('')
      refresh()
      onDone()
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setBusy('')
    }
  }

  return (
    <View className={`gap-2.5 rounded-lg border bg-panel p-3 ${task.execution?.reason === 'handed_back' ? 'border-warn/40' : task.execution?.state === 'skipped' ? 'border-line' : 'border-ok/40'}`}>
      <View className="flex-row items-center justify-between gap-2">
        <TaskExecutionBadge task={task} />
        {changed?.diffStat ? (
          <Button size="sm" onPress={() => router.navigate('Diff', { id: changed.id })}>
            <Text>{`${t('run.viewDiff')}  +${changed.diffStat.additions} −${changed.diffStat.deletions}`}</Text>
          </Button>
        ) : null}
      </View>
      <Text className="text-muted text-sm leading-[18px]">
        {task.execution?.note ? t('review.agentSaid', { agent: agentName(task.execution.agentId || worker), reason: task.execution.note }) : t('review.hint', { agent: agentName(worker) })}
      </Text>
      <TextField value={note} onChangeText={setNote} placeholder={t('review.note')} accessibilityLabel={t('review.note')} multiline />
      {error ? <Text className="text-err text-sm">{error}</Text> : null}
      <View className="flex-row flex-wrap justify-end gap-2">
        <Button online size="sm" loading={busy === 'sendBack'} disabled={Boolean(busy) || !text} onPress={() => void act('sendBack', () => client.commentAndStart(task.id, text, false, worker))}>
          <Text>{t('task.sendBack')}</Text>
        </Button>
        {/* A note is for the agent; closing the task would drop it. */}
        <Button online size="sm" variant="primary" loading={busy === 'accept'} disabled={Boolean(busy) || Boolean(text)} onPress={() => void act('accept', () => client.patchTask(task.id, 'done'))}>
          <Text>{t('task.markDone')}</Text>
        </Button>
      </View>
    </View>
  )
}
