import { useCallback, useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, FlatList, Pressable, RefreshControl, StyleSheet, Text, TextInput, View, type StyleProp, type ViewStyle } from 'react-native'
import { TandemeshClient, type AgentQuestion, type Attention, type AttentionItem } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useBadges } from '../lib/useBadges'
import { useSession } from '../lib/SessionContext'
import { tint, useTheme, type ThemeColors } from '../lib/theme'
import { Button } from './Button'

// Same colours as the web's attention reasons: approvals and questions block an agent.
const REASON_TONE: Record<Attention['reason'], 'warn' | 'info' | 'err' | 'muted'> = {
  approval: 'warn',
  question: 'info',
  failed: 'err',
  interrupted: 'muted',
}

/** Why a run or session waits on you, as a tinted tag. */
export function AttentionTag({ reason }: { reason: Attention['reason'] }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const tone = REASON_TONE[reason] ?? 'muted'
  const color = tone === 'muted' ? colors.muted : colors[tone]
  return (
    <Text style={[tagStyle, { color, borderColor: tint(color, 0.3), backgroundColor: tint(color, 0.1) }]}>
      {t(`attention.${reason}` as TranslationKey)}
    </Text>
  )
}

/**
 * Runs and sessions waiting on the signed-in person, across workspaces: the web's
 * "Needs you" filter. Acting happens on the run or session itself.
 */
export function AttentionList() {
  const { host, token } = useSession()
  const { t } = useI18n()
  const router = useRouter()
  const { needsYou } = useBadges()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(host, token))
  const [items, setItems] = useState<AttentionItem[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)

  const load = useCallback(async () => {
    try {
      const result = await client.attention()
      setItems(result.items ?? [])
      setError('')
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setLoading(false)
      setRefreshing(false)
    }
  }, [client, t])

  // The badge poll notices items come and go; follow it so the list matches the count.
  useEffect(() => {
    void load()
  }, [load, needsYou])

  if (loading) {
    return (
      <View style={styles.center}>
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }
  return (
    <FlatList
      data={items}
      keyExtractor={(item) => `${item.reason}:${item.ref}`}
      contentContainerStyle={styles.list}
      refreshControl={
        <RefreshControl
          refreshing={refreshing}
          tintColor={colors.muted}
          onRefresh={() => {
            setRefreshing(true)
            void load()
          }}
        />
      }
      ListEmptyComponent={<Text style={styles.empty}>{error || t('attention.empty')}</Text>}
      renderItem={({ item }) => (
        <Pressable
          style={styles.row}
          onPress={() =>
            item.runId
              ? router.navigate('RunDetail', { id: item.runId })
              : item.sessionId
                ? router.navigate('SessionDetail', { id: item.sessionId })
                : undefined
          }
        >
          <View style={styles.rowText}>
            <Text style={styles.rowTitle} numberOfLines={2}>{item.title}</Text>
            <Text style={styles.rowMeta}>{new Date(item.since).toLocaleString()}</Text>
          </View>
          <AttentionTag reason={item.reason} />
        </Pressable>
      )}
    />
  )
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

      {attention.reason === 'approval' ? (
        <View style={styles.actions}>
          <Button
            label={t('attention.approve')}
            variant="primary"
            size="sm"
            loading={busy === 'approved'}
            disabled={Boolean(busy)}
            onPress={() => void act('approved', () => client.decideApproval(attention.ref, 'approved'))}
          />
          <Button
            label={t('attention.deny')}
            variant="danger"
            size="sm"
            loading={busy === 'denied'}
            disabled={Boolean(busy)}
            onPress={() => void act('denied', () => client.decideApproval(attention.ref, 'denied'))}
          />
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
            label={t('attention.markRead')}
            size="sm"
            loading={busy === 'read'}
            onPress={() => void act('read', () => client.markNotificationRead(attention.ref))}
          />
        </View>
      ) : null}

      {error ? <Text style={styles.error}>{error}</Text> : null}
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
            <Button key={option} label={option} size="sm" disabled={busy} onPress={() => onAnswer(option)} />
          ))}
        </View>
      ) : null}
      <View style={styles.answerRow}>
        <TextInput
          value={draft}
          onChangeText={setDraft}
          placeholder={t('attention.answerPlaceholder')}
          placeholderTextColor={colors.faint}
          style={styles.input}
        />
        <Button
          label={t('attention.answer')}
          variant="primary"
          size="sm"
          loading={busy}
          disabled={!draft.trim()}
          onPress={() => onAnswer(draft.trim())}
        />
      </View>
    </View>
  )
}

const tagStyle = {
  alignSelf: 'flex-start',
  overflow: 'hidden',
  borderWidth: 1,
  borderRadius: 4,
  paddingHorizontal: 6,
  paddingVertical: 2,
  fontSize: 10.5,
  fontWeight: '500',
} as const

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    panel: { gap: 10, borderRadius: 8, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 12 },
    hint: { color: c.muted, fontSize: 12, lineHeight: 18 },
    actions: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
    question: { color: c.fgSoft, fontSize: 13, lineHeight: 19, marginBottom: 10 },
    answerRow: { flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 10 },
    input: {
      flex: 1,
      minHeight: 32,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      color: c.fg,
      fontSize: 13,
      paddingHorizontal: 10,
      paddingVertical: 6,
    },
    error: { color: c.err, fontSize: 12 },
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24 },
    list: { padding: 16, gap: 8, paddingBottom: 120 },
    empty: { color: c.muted, fontSize: 13, textAlign: 'center', marginTop: 32 },
    row: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 10,
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.line,
      backgroundColor: c.panel,
      padding: 12,
    },
    rowText: { flex: 1, gap: 4 },
    rowTitle: { color: c.fg, fontSize: 14, lineHeight: 20 },
    rowMeta: { color: c.faint, fontSize: 11 },
  })
