import { useEffect, useMemo, useRef, useState } from 'react'
import { ActivityIndicator, Alert, Linking, ScrollView, StyleSheet, View } from 'react-native'
import { AttentionPanel } from '../components/Attention'
import { Button } from '../components/ui/button'
import { Text } from '../components/ui/text'
import { StatusBadge } from '../components/Status'
import { TandemeshClient, type Run } from '../lib/api'
import { useRouter } from '../lib/RouterContext'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
import { useSession } from '../lib/SessionContext'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useAgentName } from '../lib/useAgentName'

const TERMINAL = ['succeeded', 'failed', 'cancelled']
// The web refreshes a run every 2 s; the transcript endpoint returns only the latest
// events, so polling stays cheap while the run is live.
const LIVE_POLL_MS = 2500

interface TranscriptEntry {
  kind: string
  text: string
  tsMs: number
  seq: number
}

export function RunDetailScreen() {
  const { t } = useI18n()
  const { params } = useRouter()
  const agentName = useAgentName()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])

  const id = params?.id ?? ''
  const { host, token } = useSession()
  const router = useRouter()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [run, setRun] = useState<Run | null>(null)
  const [entries, setEntries] = useState<TranscriptEntry[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [reload, setReload] = useState(0)
  const [acting, setActing] = useState('')
  const [actionError, setActionError] = useState('')
  const scrollRef = useRef<ScrollView>(null)
  // Follow new transcript entries only while the reader is at the bottom.
  const atBottom = useRef(true)
  const live = run ? !TERMINAL.includes(run.status) : false

  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        const [runResult, transcript] = await Promise.all([client.run(id), client.runTranscript(id)])
        if (!cancelled) {
          setRun(runResult)
          setEntries(transcript.items ?? [])
          setError('')
        }
      } catch (nextError) {
        // A failed poll keeps what is on screen; only the first load shows the error.
        if (!cancelled) setError(userFacingError(nextError, t))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void load()
    const timer = live ? setInterval(() => void load(), LIVE_POLL_MS) : null
    return () => {
      cancelled = true
      if (timer) clearInterval(timer)
    }
  }, [client, id, t, reload, live])

  useEffect(() => {
    if (live && atBottom.current) scrollRef.current?.scrollToEnd({ animated: true })
  }, [entries.length, live])

  const act = async (key: string, action: () => Promise<void>) => {
    setActing(key)
    setActionError('')
    try {
      await action()
    } catch (nextError) {
      setActionError(userFacingError(nextError, t))
    } finally {
      setActing('')
    }
  }

  const confirmCancel = () =>
    Alert.alert(t('run.cancel'), t('run.cancelConfirm'), [
      { text: t('run.keep'), style: 'cancel' },
      {
        text: t('run.cancel'),
        style: 'destructive',
        onPress: () =>
          void act('cancel', async () => {
            await client.cancelRun(id)
            setReload((n) => n + 1)
          }),
      },
    ])

  const retry = () =>
    act('retry', async () => {
      const next = await client.retryRun(id)
      router.navigate('RunDetail', { id: next.id })
    })

  if (loading) {
    return (
      <View style={styles.center}>
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }
  if (!run) {
    return (
      <View style={styles.center}>
        <Text style={styles.error}>{error || t('run.notFound')}</Text>
      </View>
    )
  }

  return (
    <ScrollView
      ref={scrollRef}
      style={styles.screen}
      contentContainerStyle={styles.content}
      scrollEventThrottle={200}
      onScroll={({ nativeEvent: { contentOffset, contentSize, layoutMeasurement } }) => {
        atBottom.current = contentOffset.y + layoutMeasurement.height >= contentSize.height - 80
      }}
    >
      {run.attention ? (
        <AttentionPanel attention={run.attention} sessionId={run.sessionId} onResolved={() => setReload((n) => n + 1)} style={styles.attention} />
      ) : null}
      <View style={styles.statusRow}>
        <StatusBadge status={run.status} />
        {live ? <Text style={styles.live}>{t('run.live')}</Text> : null}
      </View>
      {error ? <Text style={styles.error}>{error}</Text> : null}
      <Text style={styles.meta}>{agentName(run.agentId) || run.id}</Text>
      <View style={styles.actions}>
        <Button size="sm" onPress={() => router.navigate('Diff', { id: run.id })}><Text>{t('run.viewDiff')}</Text></Button>
        {run.work?.url ? (
          <Button size="sm" onPress={() => void Linking.openURL(run.work?.url ?? '')}><Text>{t('run.openSource')}</Text></Button>
        ) : null}
        {TERMINAL.includes(run.status) ? null : (
          <Button variant="danger" size="sm" loading={acting === 'cancel'} onPress={confirmCancel}><Text>{t('run.cancel')}</Text></Button>
        )}
        {run.status === 'failed' || run.status === 'cancelled' ? (
          <Button size="sm" loading={acting === 'retry'} onPress={() => void retry()}><Text>{t('run.retry')}</Text></Button>
        ) : null}
      </View>
      {actionError ? <Text style={styles.error}>{actionError}</Text> : null}
      {run.errorMessage ? <Text style={styles.error}>{run.errorMessage}</Text> : null}

      {run.prompt ? (
        <>
          <Text style={styles.section}>{t('run.prompt')}</Text>
          <Text style={styles.prompt}>{run.prompt}</Text>
        </>
      ) : null}

      <Text style={styles.section}>{t('run.transcript')}</Text>
      {entries.length === 0 ? (
        <Text style={styles.empty}>{t('run.noTranscript')}</Text>
      ) : (
        entries.map((entry) => (
          <View key={`${entry.seq}-${entry.kind}`} style={styles.entry}>
            <Text style={styles.kind}>{entry.kind}</Text>
            <Text style={styles.text}>{entry.text}</Text>
          </View>
        ))
      )}
    </ScrollView>
  )
}

const makeStyles = (c: ThemeColors) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: c.bg },
  content: { padding: 20 },
  attention: { marginBottom: 16 },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg, padding: 24 },
  meta: { color: c.muted, fontSize: font.xs, marginTop: 6 },
  statusRow: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  live: { color: c.faint, fontSize: font.xs },
  actions: { flexDirection: 'row', flexWrap: 'wrap', gap: 8, marginTop: 14 },
  error: { color: c.err, fontSize: font.sm, marginTop: 12 },
  section: { color: c.fg, fontSize: font.lg, fontWeight: '600', marginTop: 26, marginBottom: 8 },
  prompt: { color: c.fgSoft, fontSize: font.sm, lineHeight: 18 },
  empty: { color: c.muted, fontSize: font.sm },
  entry: { borderRadius: 8, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 10, marginBottom: 8 },
  kind: { color: c.faint, fontSize: font.xs, textTransform: 'uppercase', letterSpacing: 1 },
  text: { color: c.fgSoft, fontSize: font.sm, lineHeight: 18, marginTop: 4 },
})
