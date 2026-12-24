import { useEffect, useMemo, useState } from 'react'
import { StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native'
import { TandemeshClient, type AgentQuestion, type Approval, type Attention } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { useBadges } from '../lib/useBadges'
import { useSession } from '../lib/SessionContext'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
import { Badge, type BadgeVariant } from './ui/badge'
import { Button } from './ui/button'
import { Text } from './ui/text'
import { TextField } from './ui/text-field'
import { MONO } from './Markdown'

// Same colours as the web's attention reasons: approvals and questions block an agent.
const REASON_TONE: Record<Attention['reason'], BadgeVariant> = {
  direct: 'warn',
  paused: 'warn',
  terminal: 'warn',
  approval: 'warn',
  question: 'info',
  failed: 'err',
  interrupted: 'outline',
}

/** Why a run or session waits on you, as a tinted tag. */
export function AttentionTag({ reason }: { reason: Attention['reason'] }) {
  const { t } = useI18n()
  const label = reason === 'terminal' ? t('terminal.title') : t(`attention.${reason}` as TranslationKey)
  return <Badge variant={REASON_TONE[reason] ?? 'outline'}>{label}</Badge>
}

interface PanelProps {
  attention: Attention
  // Questions are listed per session; a run's question is answered from its session.
  sessionId?: string
  onResolved: () => void
  style?: StyleProp<ViewStyle>
}

/** What a run or session waits on, and the action that clears it. */
export function AttentionPanel({ attention, sessionId, onResolved, style }: PanelProps) {
  const { host, token } = useSession()
  const { t } = useI18n()
  const { refresh } = useBadges()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(host, token))
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')

  const act = async (key: string, action: () => Promise<unknown>) => {
    setBusy(key)
    setError('')
    try {
      await action()
      refresh()
      onResolved()
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setBusy('')
    }
  }

  return (
    <View style={[styles.panel, style]}>
      <AttentionTag reason={attention.reason} />
      {attention.reason === 'interrupted' ? <Text style={styles.hint}>{t('attention.interruptedHint')}</Text> : null}

      {attention.reason === 'approval' ? <ApprovalRequest approvalId={attention.ref} client={client} /> : null}

      {attention.reason === 'approval' ? (
        <View style={styles.actions}>
          <Button
            variant="primary"
            size="sm"
            loading={busy === 'approved'}
            disabled={Boolean(busy)}
            onPress={() => void act('approved', () => client.decideApproval(attention.ref, 'approved'))}
          >
            <Text>{t('attention.approve')}</Text>
          </Button>
          <Button
            variant="danger"
            size="sm"
            loading={busy === 'denied'}
            disabled={Boolean(busy)}
            onPress={() => void act('denied', () => client.decideApproval(attention.ref, 'denied'))}
          >
            <Text>{t('attention.deny')}</Text>
          </Button>
        </View>
      ) : null}

      {attention.reason === 'question' && sessionId ? (
        <QuestionForm
          questionId={attention.ref}
          sessionId={sessionId}
          client={client}
          busy={Boolean(busy)}
          onAnswer={(answer) => void act('answer', () => client.answerQuestion(attention.ref, answer))}
        />
      ) : null}

      {attention.reason === 'failed' ? (
        <View style={styles.actions}>
          <Button
            size="sm"
            loading={busy === 'read'}
            onPress={() => void act('read', () => client.markNotificationRead(attention.ref))}
          >
            <Text>{t('attention.markRead')}</Text>
          </Button>
        </View>
      ) : null}

      {error ? <Text style={styles.error}>{error}</Text> : null}
    </View>
  )
}

// Attention carries only the approval id; what the agent wants to run lives on
// the approval, and nobody should approve a command they cannot see.
function ApprovalRequest({ approvalId, client }: { approvalId: string; client: TandemeshClient }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [approval, setApproval] = useState<Approval | null>(null)

  useEffect(() => {
    let cancelled = false
    client
      .approval(approvalId)
      .then((result) => {
        if (!cancelled) setApproval(result)
      })
      .catch(() => {
        // The run's transcript shows the tool call too; the buttons still work.
      })
    return () => {
      cancelled = true
    }
  }, [client, approvalId])

  if (!approval) return null
  return (
    <View style={styles.request}>
      <Text style={styles.requestLabel}>{t('attention.wantsToRun', { tool: approval.tool })}</Text>
      {approval.command ? (
        <Text style={styles.command} selectable>
          {approval.command}
        </Text>
      ) : null}
    </View>
  )
}

interface QuestionProps {
  questionId: string
  sessionId: string
  client: TandemeshClient
  busy: boolean
  onAnswer: (answer: string) => void
}

// Attention carries only the question id; its text and options live on the session.
function QuestionForm({ questionId, sessionId, client, busy, onAnswer }: QuestionProps) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [question, setQuestion] = useState<AgentQuestion | null>(null)
  const [draft, setDraft] = useState('')

  useEffect(() => {
    let cancelled = false
    client
      .sessionQuestions(sessionId)
      .then((result) => {
        if (!cancelled) setQuestion(result.items.find((entry) => entry.id === questionId) ?? null)
      })
      .catch(() => {
        // Without the text the tag still says a question waits; the transcript shows it too.
      })
    return () => {
      cancelled = true
    }
  }, [client, sessionId, questionId])

  if (!question) return null
  return (
    <View>
      <Text style={styles.question}>{question.question}</Text>
      {question.options?.length ? (
        <View style={styles.actions}>
          {question.options.map((option) => (
            <Button key={option} size="sm" disabled={busy} onPress={() => onAnswer(option)}><Text>{option}</Text></Button>
          ))}
        </View>
      ) : null}
      <View style={styles.answerRow}>
        <TextField
          value={draft}
          onChangeText={setDraft}
          placeholder={t('attention.answerPlaceholder')}
          style={styles.input}
        />
        <Button
          variant="primary"
          loading={busy}
          disabled={!draft.trim()}
          onPress={() => onAnswer(draft.trim())}
        >
          <Text>{t('attention.answer')}</Text>
        </Button>
      </View>
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    panel: { gap: 10, borderRadius: 8, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 12 },
    hint: { color: c.muted, fontSize: font.sm, lineHeight: 18 },
    request: { gap: 6 },
    requestLabel: { color: c.muted, fontSize: font.sm },
    command: {
      fontFamily: MONO,
      fontSize: font.sm,
      lineHeight: 18,
      color: c.fg,
      backgroundColor: c.panel2,
      borderRadius: 6,
      paddingHorizontal: 10,
      paddingVertical: 8,
      overflow: 'hidden',
    },
    actions: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
    question: { color: c.fgSoft, fontSize: font.base, lineHeight: 19, marginBottom: 10 },
    answerRow: { flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 10 },
    input: { flex: 1 },
    error: { color: c.err, fontSize: font.sm },
  })
