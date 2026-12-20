import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native'
import { Modal } from './Modal'
import { TandemeshClient, type Agent, type Run } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useTheme, type ThemeColors } from '../lib/theme'
import { Button } from './Button'
import { DIALOG_WIDTH } from '../lib/layout'
import { closeUnlessTyping } from '../lib/modalBack'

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
    <Modal visible transparent animationType="fade" onRequestClose={closeUnlessTyping(onClose)}>
      <KeyboardAvoidingView style={styles.backdrop} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
        <Pressable style={StyleSheet.absoluteFill} onPress={onClose} />
        <View style={styles.dialog}>
          <Text style={styles.title}>{t('task.startAgent')}</Text>
          <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={styles.body}>
            <Text style={styles.label}>{t('task.agent')}</Text>
            {agents === null ? (
              <ActivityIndicator color={colors.muted} />
            ) : (
              <View style={styles.agents}>
                {agents.map((agent) => (
                  <Pressable
                    key={agent.id}
                    style={[styles.agent, agent.id === agentId && styles.agentActive]}
                    onPress={() => setAgentId(agent.id)}
                  >
                    <Text style={styles.agentText}>{agent.name || agent.id}</Text>
                  </Pressable>
                ))}
              </View>
            )}
            <Text style={styles.label}>{t('task.repository')}</Text>
            <TextInput
              value={repo}
              onChangeText={setRepo}
              placeholder={t('task.repoPlaceholder')}
              placeholderTextColor={colors.faint}
              autoCapitalize="none"
              autoCorrect={false}
              style={styles.input}
            />
            <Text style={styles.label}>{t('task.promptOptional')}</Text>
            <TextInput
              value={prompt}
              onChangeText={setPrompt}
              placeholder={t('task.promptPlaceholder')}
              placeholderTextColor={colors.faint}
              multiline
              style={[styles.input, styles.prompt]}
            />
            {error ? <Text style={styles.error}>{error}</Text> : null}
          </ScrollView>
          <View style={styles.actions}>
            <Button label={t('common.cancel')} variant="ghost" size="sm" onPress={onClose} />
            <Button
              label={t('task.start')}
              variant="primary"
              size="sm"
              loading={starting}
              disabled={!agentId}
              onPress={() => void start()}
            />
          </View>
        </View>
      </KeyboardAvoidingView>
    </Modal>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    backdrop: { flex: 1, backgroundColor: 'rgba(0,0,0,0.55)', justifyContent: 'center', padding: 20 },
    dialog: { ...DIALOG_WIDTH, maxHeight: '85%', borderRadius: 12, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 18 },
    title: { color: c.fg, fontSize: 16, fontWeight: '600' },
    body: { paddingTop: 4 },
    label: { color: c.muted, fontSize: 12, marginTop: 14, marginBottom: 6 },
    agents: { flexDirection: 'row', flexWrap: 'wrap', gap: 6 },
    agent: { borderRadius: 6, borderWidth: 1, borderColor: c.line2, paddingHorizontal: 10, paddingVertical: 7 },
    agentActive: { backgroundColor: c.panel2, borderColor: c.accent2 },
    agentText: { color: c.fgSoft, fontSize: 12 },
    input: {
      minHeight: 36,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      color: c.fg,
      fontSize: 13,
      paddingHorizontal: 10,
      paddingVertical: 8,
    },
    prompt: { minHeight: 80, textAlignVertical: 'top' },
    error: { color: c.err, fontSize: 12, marginTop: 10 },
    actions: { flexDirection: 'row', justifyContent: 'flex-end', gap: 8, marginTop: 16 },
  })
