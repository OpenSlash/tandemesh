import { useEffect, useRef, useState, type ReactNode } from 'react'
import { ActivityIndicator, Alert, Linking, Pressable, ScrollView, View } from 'react-native'
import { ChevronDown, ChevronRight } from 'lucide-react-native'
import { Icon } from '../components/ui/icon'
import { AttentionPanel } from '../components/Attention'
import { ChatComposer } from '../components/chat/ChatComposer'
import { KeyboardSpace } from '../components/KeyboardSpace'
import { RunTimeline } from '../components/RunTimeline'
import { PageMenu } from '../components/PageHeaderActions'
import { usePageHeader } from '../lib/PageHeader'
import { Markdown } from '../components/Markdown'
import { Button } from '../components/ui/button'
import { Text } from '../components/ui/text'
import { StatusBadge } from '../components/Status'
import { TandemeshApiError, TandemeshClient, type Machine, type Run, type TimelineRow } from '../lib/api'
import { useRouter } from '../lib/RouterContext'
import { useTheme } from '../lib/theme'
import { useConnectivity, useSession } from '../lib/SessionContext'
import { RunFailure } from '../components/RunFailure'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useAgentName } from '../lib/useAgentName'
import { waitText } from '../lib/wait'
import { formatDate, formatTime } from '../lib/i18n'

const TERMINAL = ['succeeded', 'failed', 'cancelled']
// In one of these the run has an agent at work that can be told something.
const TAKES_MESSAGES = new Set(['leased', 'preparing', 'running', 'waiting_approval'])
// The timeline holds only the newest rows, so polling stays cheap while the run is live.
const LIVE_POLL_MS = 2500
const SETTLE_TRIES = 5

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
  const [rows, setRows] = useState<TimelineRow[]>([])
  const [result, setResult] = useState('')
  const [hasMore, setHasMore] = useState(false)
  const [machines, setMachines] = useState<Machine[]>([])
  const [draft, setDraft] = useState('')
  const [telling, setTelling] = useState(false)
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
  const settling = Boolean(run) && !live && !rows.some((row) => row.kind === 'event' && (row.event.type === 'run.finished' || row.event.type === 'run.cancelled'))

  // What the phone kept, until the plane answers.
  useEffect(() => {
    let cancelled = false
    // Each on its own: a phone that kept a run from before timelines still shows the run.
    void Promise.allSettled([client.saved.run(id), client.saved.runTimeline(id)]).then(([kept, timeline]) => {
      if (cancelled) return
      if (kept.status === 'fulfilled') {
        setRun((current) => current ?? kept.value)
        setLoading(false)
      }
      if (timeline.status === 'fulfilled') {
        setRows((current) => (current.length ? current : timeline.value.rows ?? []))
        setResult((current) => current || timeline.value.result)
        setHasMore(timeline.value.hasMore)
      }
    })
    return () => {
      cancelled = true
    }
  }, [client, id])

  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        const [next, timeline] = await Promise.all([client.run(id), client.runTimeline(id)])
        if (!cancelled) {
          setRun(next)
          setRows(timeline.rows ?? [])
          setResult(timeline.result)
          setHasMore(timeline.hasMore)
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
    // The plane marks a run ended before it records the end, so an ended one is
    // read a few times more until the end shows.
    let tries = 0
    const timer = live || settling ? setInterval(() => {
      if (!live && ++tries > SETTLE_TRIES) {
        clearInterval(timer!)
        return
      }
      void load()
    }, LIVE_POLL_MS) : null
    return () => {
      cancelled = true
      if (timer) clearInterval(timer)
    }
  }, [client, id, t, reload, live, settling, reconnects])

  useEffect(() => {
    if (live && atBottom.current) scrollRef.current?.scrollToEnd({ animated: true })
  }, [rows, live])

  useEffect(() => {
    let cancelled = false
    client.machines().then((list) => !cancelled && setMachines(list.items ?? [])).catch(() => {})
    return () => {
      cancelled = true
    }
  }, [client])
  const machineName = (machineId: string) => machines.find((m) => m.id === machineId)?.name ?? machineId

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

  const tell = async () => {
    const sent = draft
    const text = sent.trim()
    if (!text) return
    setTelling(true)
    setActionError('')
    try {
      await client.messageRun(id, text)
      // What was typed while it went out stays.
      setDraft((current) => (current === sent ? '' : current))
      setReload((n) => n + 1)
    } catch (nextError) {
      // 409: the run ended meanwhile; the poll shows it.
      setActionError(nextError instanceof TandemeshApiError && nextError.status === 409 ? t('run.told.missed.late') : userFacingError(nextError, t))
    } finally {
      setTelling(false)
    }
  }

  // Where the run leads, in the header's menu rather than as buttons on the page.
  const { header, menuOpen, closeMenu } = usePageHeader({
    title: t('run.title'),
    menuLabel: t('terminal.more'),
    menu: run ? [
      ...(run.detailsClearedAt ? [] : [{ key: 'changes', label: t('run.viewDiff'), symbol: 'arrow.triangle.branch', icon: 'changes' as const }]),
      ...(run.work?.url ? [{ key: 'source', label: t('run.openSource'), symbol: 'arrow.up.right.square', icon: 'preview' as const }] : []),
    ] : [],
  }, {
    pick: (key) => {
      if (key === 'changes') router.navigate('Diff', { id })
      else if (key === 'source' && run?.work?.url) void Linking.openURL(run.work.url)
    },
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

  const terminal = TERMINAL.includes(run.status)
  const tokens = (run.inputTokens ?? 0) + (run.outputTokens ?? 0)
  const meta = [
    run.machineId ? `${t('run.machine')} ${machineName(run.machineId)}` : '',
    run.attempt ? `${t('run.attempt')} ${run.attempt}` : '',
    run.model ? `${t('run.model')} ${run.model}` : '',
    tokens ? `${t('run.tokensIn')} ${run.inputTokens ?? 0} · ${t('run.tokensOut')} ${run.usageEstimated ? '~' : ''}${run.outputTokens ?? 0}` : '',
  ].filter(Boolean)

  return (
    <KeyboardSpace className="flex-1 bg-bg">
      {/* Outside the page that follows the timeline, or it would scroll out of sight. */}
      {run.attention ? (
        <ScrollView className="max-h-[50%] grow-0 border-b border-line" contentContainerClassName="px-5 py-4" keyboardShouldPersistTaps="handled">
          <AttentionPanel attention={run.attention} sessionId={run.sessionId} onResolved={() => setReload((n) => n + 1)} />
        </ScrollView>
      ) : null}
      <ScrollView
        ref={scrollRef}
        className="flex-1 bg-bg"
        contentContainerClassName="p-5"
        keyboardShouldPersistTaps="handled"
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
        {run.status === 'queued' && run.retryAt ? (
          <View className="mt-2 flex-row flex-wrap items-center gap-2">
            <Text className="shrink text-warn text-sm">{t('run.retryWaiting', { count: run.retries ?? 1, time: formatTime(run.retryAt) })}</Text>
            <Button online size="sm" loading={acting === 'retry'} onPress={() => void retry()}><Text>{t('run.retryNow')}</Text></Button>
          </View>
        ) : null}
        {error && !offline ? <Text className="mt-3 text-err text-sm">{error}</Text> : null}
        {agentName(run.agentId) ? <Text className="mt-1.5 text-muted text-xs">{agentName(run.agentId)}</Text> : null}
        {meta.length ? <Text className="mt-0.5 text-dim text-xs">{meta.join(' · ')}</Text> : null}
        {terminal ? null : (
          <View className="flex-row mt-3.5">
            <Button online variant="danger" size="sm" loading={acting === 'cancel'} onPress={confirmCancel}><Text>{t('run.cancel')}</Text></Button>
          </View>
        )}
        {run.status === 'failed' || run.status === 'cancelled' ? (
          <View className="flex-row mt-3.5">
            <Button online variant="primary" size="sm" loading={acting === 'retry'} onPress={() => void retry()}><Text>{t('run.retry')}</Text></Button>
          </View>
        ) : null}
        {actionError ? <Text className="mt-3 text-err text-sm">{actionError}</Text> : null}
        {run.status === 'failed' && run.errorMessage ? <RunFailure className="mt-3" code={run.errorCode} message={run.errorMessage} /> : null}

        {run.prompt ? (
          <Fold title={t('run.prompt')}>
            <View className="rounded-lg border-hairline border-line p-2.5 bg-panel">
              <Markdown text={run.prompt} />
            </View>
          </Fold>
        ) : null}

        {terminal && result ? (
          <Fold title={t('run.result')} initiallyOpen>
            <View className="rounded-lg border-hairline border-line p-2.5 bg-panel">
              <Markdown text={result} />
            </View>
          </Fold>
        ) : null}

        <Fold title={t('run.transcript')} initiallyOpen>
          {run.detailsClearedAt ? <Text className="mb-2 text-muted text-xs">{t('run.detailsCleared', { date: formatDate(run.detailsClearedAt) })}</Text> : null}
          {hasMore ? <Text className="mb-2 text-muted text-xs">{t('run.timelineTruncated')}</Text> : null}
          <RunTimeline rows={rows} machineName={machineName} />
        </Fold>
      </ScrollView>
      {TAKES_MESSAGES.has(run.status) ? (
        <ChatComposer value={draft} onChange={setDraft} onSend={() => void tell()} placeholder={t('session.tellPlaceholder')} sending={telling} />
      ) : null}
      {menuOpen ? <PageMenu header={header} onClose={closeMenu} /> : null}
    </KeyboardSpace>
  )
}

/** A part of the run that folds away under its title. */
function Fold({ title, initiallyOpen = false, children }: { title: string; initiallyOpen?: boolean; children: ReactNode }) {
  const [open, setOpen] = useState(initiallyOpen)
  return (
    <View className="mt-[26px]">
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        hitSlop={6}
        className="mb-2 flex-row items-center gap-1.5"
        onPress={() => setOpen((value) => !value)}
      >
        <Icon as={open ? ChevronDown : ChevronRight} size={18} className="text-muted" />
        <Text className="text-fg text-lg font-semibold">{title}</Text>
      </Pressable>
      {open ? children : null}
    </View>
  )
}
