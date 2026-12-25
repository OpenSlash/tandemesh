import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, StyleSheet } from 'react-native'
import { TandemeshClient, type Agent, type Run } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
import { Button } from './ui/button'
import { Text } from './ui/text'
import { Dialog } from './ui/dialog'
import { Picker } from './ui/select'
import { TextField } from './ui/text-field'

interface Props {
  taskId: string
  // The task's assignee, preselected as on the web.
  defaultAgentId?: string
  onClose: () => void
  onStarted: (run: Run) => void
}

/** Start an agent on a task: the web's "Start agent" dialog without groups and roles. */
export function StartRunSheet({ taskId, defaultAgentId, onClose, onStarted }: Props) {
  const { host, token } = useSession()
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(host, token))
  const [agents, setAgents] = useState<Agent[] | null>(null)
  const [agentId, setAgentId] = useState(defaultAgentId ?? '')
  const [repo, setRepo] = useState('')
  const [prompt, setPrompt] = useState('')
  const [starting, setStarting] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    let cancelled = false
    client
      .agents(workspace.id)
      .then((result) => {
        if (cancelled) return
        setAgents(result.items)
        setAgentId((current) => current || result.items[0]?.id || '')
      })
      .catch((nextError) => {
        if (!cancelled) {
          setAgents([])
          setError(userFacingError(nextError, t))
        }
      })
    return () => {
      cancelled = true
    }
  }, [client, workspace.id, t])

  const start = async () => {
    setStarting(true)
    setError('')
    try {
      const run = await client.startTaskRun(taskId, {
        agentId,
        repo: repo.trim(),
        prompt: prompt.trim() || undefined,
      })
      onStarted(run)
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setStarting(false)
    }
  }

  return (
    <Dialog
      title={t('task.startAgent')}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onPress={onClose}><Text>{t('common.cancel')}</Text></Button>
          <Button variant="primary" loading={starting} disabled={!agentId} onPress={() => void start()}><Text>{t('task.start')}</Text></Button>
        </>
      }
    >
      <Text style={styles.label}>{t('task.agent')}</Text>
      {agents === null ? (
        <ActivityIndicator color={colors.muted} />
      ) : (
        <Picker
          value={agentId}
          label={t('task.agent')}
          options={agents.map((agent) => ({ value: agent.id, label: agent.name || agent.id }))}
          onChange={setAgentId}
          empty={t('agents.empty')}
        />
      )}
      <TextField
        label={t('task.repository')}
        value={repo}
        onChangeText={setRepo}
        placeholder={t('task.repoPlaceholder')}
        autoCapitalize="none"
        autoCorrect={false}
        style={styles.field}
      />
      <TextField
        label={t('task.promptOptional')}
        value={prompt}
        onChangeText={setPrompt}
        placeholder={t('task.promptPlaceholder')}
        multiline
        style={styles.field}
      />
      {error ? <Text style={styles.error}>{error}</Text> : null}
    </Dialog>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    label: { color: c.muted, fontSize: font.sm, marginBottom: 6 },
    field: { marginTop: 14 },
    error: { color: c.err, fontSize: font.sm, marginTop: 10 },
  })
