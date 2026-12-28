import { useEffect, useRef, useState } from 'react'
import { ActivityIndicator, Alert, Linking, ScrollView, View } from 'react-native'
import { AttentionPanel } from '../components/Attention'
import { Markdown } from '../components/Markdown'
import { Button } from '../components/ui/button'
import { Text } from '../components/ui/text'
import { StatusBadge } from '../components/Status'
import { TandemeshClient, type Run } from '../lib/api'
import { useRouter } from '../lib/RouterContext'
import { useTheme } from '../lib/theme'
import { useConnectivity, useSession } from '../lib/SessionContext'
import { RunFailure } from '../components/RunFailure'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useAgentName } from '../lib/useAgentName'
import { waitText } from '../lib/wait'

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
  const { offline, reconnects } = useConnectivity()
  const live = run ? !TERMINAL.includes(run.status) : false

  // What the phone kept, until the plane answers.
  useEffect(() => {
    let cancelled = false
    Promise.all([client.saved.run(id), client.saved.runTranscript(id)])
      .then(([kept, transcript]) => {
        if (cancelled) return
        setRun((current) => current ?? kept)
        setEntries((current) => (current.length ? current : transcript.items ?? []))
        setLoading(false)
      })
      .catch(() => {})
    return () => {
      cancelled = true
    }
  }, [client, id])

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
  }, [client, id, t, reload, live, reconnects])

  useEffect(() => {
    if (live && atBottom.current) scrollRef.current?.scrollToEnd({ animated: true })
  }, [entries, live])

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
      <View className="flex-1 items-center justify-center p-6 bg-bg">
        <ActivityIndicator color={colors.muted} />
      </View>
    )
  }
  if (!run) {
    return (
      <View className="flex-1 items-center justify-center p-6 bg-bg">
        <Text className="mt-3 text-err text-sm">{error || t('run.notFound')}</Text>
      </View>
    )
  }

  return (
    <View className="flex-1 bg-bg">
      {/* Outside the page that follows the transcript, or it would scroll out of sight. */}
      {run.attention ? (
        <ScrollView className="max-h-[50%] grow-0 border-b border-line" contentContainerClassName="px-5 py-4" keyboardShouldPersistTaps="handled">
          <AttentionPanel attention={run.attention} sessionId={run.sessionId} onResolved={() => setReload((n) => n + 1)} />
        </ScrollView>
      ) : null}
      <ScrollView
        ref={scrollRef}
        className="flex-1 bg-bg"
        contentContainerClassName="p-5"
        scrollEventThrottle={200}
        onScroll={({ nativeEvent: { contentOffset, contentSize, layoutMeasurement } }) => {
          atBottom.current = contentOffset.y + layoutMeasurement.height >= contentSize.height - 80
        }}
      >
        <View className="flex-row items-center gap-2.5">
          <StatusBadge status={run.status} />
          {live && !offline ? <Text className="text-dim text-xs">{t('run.live')}</Text> : null}
        </View>
        {run.status === 'queued' && run.waitingFor ? <Text className="mt-2 text-warn text-sm">{waitText(t, run.waitingFor)}</Text> : null}
        {error && !offline ? <Text className="mt-3 text-err text-sm">{error}</Text> : null}
        <Text className="mt-1.5 text-muted text-xs">{agentName(run.agentId) || run.id}</Text>
        <View className="flex-row flex-wrap gap-2 mt-3.5">
          <Button size="sm" onPress={() => router.navigate('Diff', { id: run.id })}><Text>{t('run.viewDiff')}</Text></Button>
          {run.work?.url ? (
            <Button size="sm" onPress={() => void Linking.openURL(run.work?.url ?? '')}><Text>{t('run.openSource')}</Text></Button>
          ) : null}
          {TERMINAL.includes(run.status) ? null : (
            <Button online variant="danger" size="sm" loading={acting === 'cancel'} onPress={confirmCancel}><Text>{t('run.cancel')}</Text></Button>
          )}
          {run.status === 'failed' || run.status === 'cancelled' ? (
            <Button online variant="primary" size="sm" loading={acting === 'retry'} onPress={() => void retry()}><Text>{t('run.retry')}</Text></Button>
          ) : null}
        </View>
        {actionError ? <Text className="mt-3 text-err text-sm">{actionError}</Text> : null}
        {run.errorMessage ? <RunFailure className="mt-3" code={run.errorCode} message={run.errorMessage} /> : null}

        {run.prompt ? (
          <>
            <Text className="mt-[26px] mb-2 text-fg text-lg font-semibold">{t('run.prompt')}</Text>
            <Text className="text-fg-soft text-sm leading-[18px]">{run.prompt}</Text>
          </>
        ) : null}

        <Text className="mt-[26px] mb-2 text-fg text-lg font-semibold">{t('run.transcript')}</Text>
        {entries.length === 0 ? (
          <Text className="text-muted text-sm">{t('run.noTranscript')}</Text>
        ) : (
          entries.map((entry) => (
            <View key={`${entry.seq}-${entry.kind}`} className="rounded-lg border border-line p-2.5 mb-2 bg-panel">
              {entry.kind.startsWith('message') ? (
                <Markdown text={entry.text} />
              ) : (
                <>
                  <Text className="text-dim text-xs uppercase tracking-[1px]">{entry.kind}</Text>
                  <Text className="mt-1 text-fg-soft text-sm leading-[18px]">{entry.text}</Text>
                </>
              )}
            </View>
          ))
        )}
      </ScrollView>
    </View>
  )
}
