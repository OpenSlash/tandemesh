import { useEffect, useState } from 'react'
import { View } from 'react-native'
import { TandemeshClient, type AgentQuestion, type Approval, type Attention } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { useBadges } from '../lib/useBadges'
import { useConnectivity, useSession } from '../lib/SessionContext'
import { Badge, type BadgeVariant } from './ui/badge'
import { Button } from './ui/button'
import { Text } from './ui/text'
import { TextField } from './ui/text-field'
import { cn } from '../lib/utils'

// Same colours as the web's attention reasons: approvals and questions block an agent.
const REASON_TONE: Record<Attention['reason'], BadgeVariant> = {
  direct: 'warn',
  paused: 'warn',
  terminal: 'warn',
  approval: 'warn',
  question: 'info',
  failed: 'err',
  interrupted: 'outline',
  confirm: 'warn',
  review: 'ok',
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
  className?: string
}

/** What a run or session waits on, and the action that clears it. */
export function AttentionPanel({ attention, sessionId, onResolved, className }: PanelProps) {
  const { host, token } = useSession()
  const { t } = useI18n()
  const { refresh } = useBadges()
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
    <View className={cn('gap-2.5 rounded-lg border border-line bg-panel p-3', className)}>
      <View className="flex-row"><AttentionTag reason={attention.reason} /></View>
      {attention.reason === 'interrupted' ? <Text className="text-muted text-sm leading-[18px]">{t('attention.interruptedHint')}</Text> : null}

      {attention.reason === 'approval' ? <ApprovalRequest approvalId={attention.ref} client={client} /> : null}

      {attention.reason === 'approval' ? (
        <View className="flex-row flex-wrap gap-2">
          <Button
            online
            variant="primary"
            size="sm"
            loading={busy === 'approved'}
            disabled={Boolean(busy)}
            onPress={() => void act('approved', () => client.decideApproval(attention.ref, 'approved'))}
          >
            <Text>{t('attention.approve')}</Text>
          </Button>
          <Button
            online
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
        <View className="flex-row flex-wrap gap-2">
          <Button
            online
            size="sm"
            loading={busy === 'read'}
            onPress={() => void act('read', () => client.markNotificationRead(attention.ref))}
          >
            <Text>{t('attention.markRead')}</Text>
          </Button>
        </View>
      ) : null}

      {error ? <Text className="text-err text-sm">{error}</Text> : null}
    </View>
  )
}

// Attention carries only the approval id; what the agent wants to run lives on
// the approval, and nobody should approve a command they cannot see.
function ApprovalRequest({ approvalId, client }: { approvalId: string; client: TandemeshClient }) {
  const { t } = useI18n()
  const { reconnects } = useConnectivity()
  const [approval, setApproval] = useState<Approval | null>(null)

  useEffect(() => {
    let cancelled = false
    client.saved
      .approval(approvalId)
      .then((kept) => {
        if (!cancelled) setApproval((current) => current ?? kept)
      })
      .catch(() => {
        // Nothing kept: the plane's answer comes first.
      })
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
  }, [client, approvalId, reconnects])

  if (!approval) return null
  return (
    <View className="gap-1.5">
      <Text className="text-muted text-sm">{t('attention.wantsToRun', { tool: approval.tool })}</Text>
      {approval.command ? (
        <Text className="rounded-md px-2.5 py-2 text-sm leading-[18px] text-fg bg-panel2 overflow-hidden font-mono" selectable>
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
  const { reconnects } = useConnectivity()
  const [question, setQuestion] = useState<AgentQuestion | null>(null)
  const [draft, setDraft] = useState('')

  useEffect(() => {
    let cancelled = false
    client.saved
      .sessionQuestions(sessionId)
      .then((kept) => {
        if (!cancelled) setQuestion((current) => current ?? kept.items.find((entry) => entry.id === questionId) ?? null)
      })
      .catch(() => {
        // Nothing kept: the plane's answer comes first.
      })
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
  }, [client, sessionId, questionId, reconnects])

  if (!question) return null
  return (
    <View>
      <Text className="mb-2.5 text-fg-soft text-base leading-[19px]">{question.question}</Text>
      {question.options?.length ? (
        <View className="flex-row flex-wrap gap-2">
          {question.options.map((option) => (
            <Button online key={option} size="sm" disabled={busy} onPress={() => onAnswer(option)}><Text>{option}</Text></Button>
          ))}
        </View>
      ) : null}
      <View className="flex-row items-center gap-2 mt-2.5">
        <TextField
          value={draft}
          onChangeText={setDraft}
          placeholder={t('attention.answerPlaceholder')}
          containerClassName="flex-1"
        />
        <Button
          online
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
