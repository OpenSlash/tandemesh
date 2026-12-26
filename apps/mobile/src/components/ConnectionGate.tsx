import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { ActivityIndicator, AppState, Pressable, ScrollView, View } from 'react-native'
import { ChevronRight } from 'lucide-react-native'
import { WORKSPACES_PATH, type Workspace } from '../lib/api'
import { clearCache, recall } from '../lib/cache'
import { connect, isUnauthorized, type Connected } from '../lib/connection'
import { wakeTailnet } from '../lib/tailnet'
import { userFacingError } from '../lib/errors'
import { formatDate, formatTime, useI18n } from '../lib/i18n'
import { OfflineContext, SessionContext } from '../lib/SessionContext'
import { useTheme } from '../lib/theme'
import { withHost, type MobileSession } from '../lib/session'
import { WorkspaceContext } from '../lib/WorkspaceContext'
import { HostList } from './HostList'
import { BrandLoader } from './BrandLoader'
import { BelowTop, Screen, useTopInset } from './Screen'
import { Button } from './ui/button'
import { Dialog } from './ui/dialog'
import { Icon } from './ui/icon'
import { Text } from './ui/text'

const RECONNECT_MS = 5000
// A revoked token does not recover by retrying, but a single refusal is not proof of one:
// another network may have a different server at the plane's LAN address.
const MAX_REFUSALS = 2
// A quick reconnect after resume should not flash the strip, which moves the page.
const STRIP_DELAY_MS = 1000

type Phase = { kind: 'connecting' } | { kind: 'failed'; error: unknown } | { kind: 'ready' }

interface ConnectionValue {
  host: string
  hosts: string[]
  // Resolves true once the plane answered at url; it then becomes the active address.
  switchHost: (url: string) => Promise<boolean>
  // Whether the regular poll reached the plane: a failure has the connection checked.
  report: (reachable: boolean) => void
}

const ConnectionContext = createContext<ConnectionValue | null>(null)

export function useConnection(): ConnectionValue {
  const value = useContext(ConnectionContext)
  if (!value) throw new Error('ConnectionGate is missing')
  return value
}

interface Props {
  session: MobileSession
  onSessionChange: (session: MobileSession) => void
  onSignOut: () => void
  children: ReactNode
}

// Nothing past pairing renders until the plane answers or the phone kept what it said, and every failure leaves a way out:
// retry, another address, or pairing again. Once it answered, the pages stay readable
// however long the plane is away; only a pairing that is no longer valid ends them.
export function ConnectionGate({ session, onSessionChange, onSignOut, children }: Props) {
  const [phase, setPhase] = useState<Phase>({ kind: 'connecting' })
  const [workspaces, setWorkspaces] = useState<Workspace[]>([])
  const [selectedId, setSelectedId] = useState('')
  const [offline, setOffline] = useState(false)
  // Checking the connection again after the app comes back.
  const [resuming, setResuming] = useState(false)
  // The strip is delayed, but terminal sockets must wait for wakeTailnet
  // and the address probe to replace any stale loopback ports immediately.
  const [routePending, setRoutePending] = useState(false)
  const [reconnects, setReconnects] = useState(0)
  const refusals = useRef(0)
  const lastContact = useRef(0)
  // Refs keep the callbacks stable so effects do not re-run on every parent render.
  const sessionRef = useRef(session)
  const onSessionChangeRef = useRef(onSessionChange)
  const phaseRef = useRef(phase)
  sessionRef.current = session
  onSessionChangeRef.current = onSessionChange
  phaseRef.current = phase

  const apply = useCallback((connected: Connected) => {
    const current = sessionRef.current
    if (connected.host !== current.host) onSessionChangeRef.current(withHost(current, connected.host))
    setRoutePending(false)
    setWorkspaces(connected.workspaces)
    setSelectedId((id) =>
      connected.workspaces.some((item) => item.id === id) ? id : connected.workspaces[0]?.id ?? '',
    )
    refusals.current = 0
    lastContact.current = Date.now()
    setOffline(false)
    // Pages load again what they missed.
    if (phaseRef.current.kind === 'ready') setReconnects((count) => count + 1)
    setPhase({ kind: 'ready' })
  }, [])

  const reconnect = useCallback(
    async (hosts?: string[]) => {
      const current = sessionRef.current
      apply(await connect(hosts ?? current.hosts, current.token))
    },
    [apply],
  )

  const start = useCallback(() => {
    setPhase({ kind: 'connecting' })
    reconnect().catch((error: unknown) => setPhase({ kind: 'failed', error }))
  }, [reconnect])

  // The built-in tailnet node is woken first: its loopback ports may have died with the
  // app in the background, and every retry would hit the dead port otherwise.
  const background = useCallback(
    () =>
      wakeTailnet()
        .then(() => reconnect())
        .catch((error: unknown) => {
          if (isUnauthorized(error)) refusals.current += 1
          if (refusals.current >= MAX_REFUSALS) {
            refusals.current = 0
            setOffline(false)
            void clearCache()
            setPhase({ kind: 'failed', error })
          } else setOffline(true)
        }),
    [reconnect],
  )

  const resume = useCallback(() => {
    const timer = setTimeout(() => setResuming(true), STRIP_DELAY_MS)
    void background().finally(() => {
      clearTimeout(timer)
      setResuming(false)
    })
  }, [background])

  // With what an earlier launch kept, the pages open at once and the plane is looked for
  // behind them; terminals wait for its address.
  useEffect(() => {
    const kept = recall<{ items?: Workspace[] }>(WORKSPACES_PATH)
    if (!kept?.value.items?.length) {
      start()
      return
    }
    lastContact.current = kept.at
    setRoutePending(true)
    setWorkspaces(kept.value.items)
    setSelectedId(kept.value.items[0].id)
    setPhase({ kind: 'ready' })
    resume()
  }, [start, resume])

  useEffect(() => {
    if (!offline) return
    let timer: ReturnType<typeof setTimeout>
    let stopped = false
    // One attempt at a time: a dead address takes longer than the pause between them.
    const again = () => {
      timer = setTimeout(() => void background().finally(() => { if (!stopped) again() }), RECONNECT_MS)
    }
    again()
    return () => {
      stopped = true
      clearTimeout(timer)
    }
  }, [offline, background])

  useEffect(() => {
    // The network often changes while the app is in the background, and iOS closes a
    // suspended app's sockets. Only a real trip to the background counts: pulling down
    // Control Center makes the app inactive, not backgrounded.
    let away = false
    const subscription = AppState.addEventListener('change', (state) => {
      if (state === 'background') {
        away = true
        setRoutePending(true)
      }
      if (state !== 'active' || !away) return
      away = false
      if (phaseRef.current.kind === 'failed') start()
      else if (phaseRef.current.kind === 'ready') {
        setRoutePending(true)
        resume()
      }
    })
    return () => subscription.remove()
  }, [start, resume])

  const switchHost = useCallback(
    async (url: string) => {
      try {
        await reconnect([url])
        return true
      } catch {
        return false
      }
    },
    [reconnect],
  )

  // One failed request may be a hiccup, so the connection is checked before anyone is told.
  const report = useCallback((reachable: boolean) => {
    if (reachable) lastContact.current = Date.now()
    else if (phaseRef.current.kind === 'ready') void background()
  }, [background])

  const connection = useMemo(
    () => ({ host: session.host, hosts: session.hosts, switchHost, report }),
    [session.host, session.hosts, switchHost, report],
  )
  const sessionValue = useMemo(
    () => ({ host: session.host, token: session.token, routePending, onSignOut }),
    [session.host, session.token, routePending, onSignOut],
  )
  const away = offline || resuming
  const offlineValue = useMemo(() => ({ offline: away, reconnects }), [away, reconnects])
  const workspace = workspaces.find((item) => item.id === selectedId) ?? workspaces[0]
  const workspaceValue = useMemo(
    () => (workspace ? { workspace, workspaces, selectWorkspace: setSelectedId } : null),
    [workspace, workspaces],
  )

  if (phase.kind === 'connecting') return <Connecting host={session.host} />
  if (phase.kind === 'failed') {
    return (
      <Failed error={phase.error} session={session} onRetry={start} onPick={switchHost} onSignOut={onSignOut} />
    )
  }
  if (!workspaceValue) return <NoWorkspaces onRetry={start} onSignOut={onSignOut} />

  return (
    <ConnectionContext.Provider value={connection}>
      <SessionContext.Provider value={sessionValue}>
        <WorkspaceContext.Provider value={workspaceValue}>
          <OfflineContext.Provider value={offlineValue}>
            {away ? <OfflineStrip since={lastContact.current} session={session} onRetry={background} onPick={switchHost} /> : null}
            <BelowTop shifted={away}>{children}</BelowTop>
          </OfflineContext.Provider>
        </WorkspaceContext.Provider>
      </SessionContext.Provider>
    </ConnectionContext.Provider>
  )
}

function Connecting({ host }: { host: string }) {
  const { t } = useI18n()
  return (
    <Screen>
      <View className="flex-1 items-center justify-center p-6 gap-2.5">
        <BrandLoader />
        <Text className="text-fg-soft text-base leading-[20px] mt-[18px]">{t('connect.connecting')}</Text>
        <Text className="text-muted text-sm">{host}</Text>
      </View>
    </Screen>
  )
}

interface FailedProps {
  error: unknown
  session: MobileSession
  onRetry: () => void
  onPick: (url: string) => Promise<boolean>
  onSignOut: () => void
}

function Failed({ error, session, onRetry, onPick, onSignOut }: FailedProps) {
  const { t } = useI18n()
  const unauthorized = isUnauthorized(error)
  return (
    <Screen>
      <ScrollView contentContainerClassName="grow justify-center p-6 gap-3.5" keyboardShouldPersistTaps="handled">
        <Text className="text-fg text-[22px] font-semibold">{t(unauthorized ? 'connect.unauthorizedTitle' : 'connect.offlineTitle')}</Text>
        <Text className="text-fg-soft text-base leading-[20px]">{unauthorized ? t('connect.unauthorizedBody') : userFacingError(error, t)}</Text>
        <Button variant={unauthorized ? 'secondary' : 'primary'} onPress={onRetry}><Text>{t('common.retry')}</Text></Button>
        <View className="rounded-xl border border-line p-3.5 bg-panel">
          <HostList hosts={session.hosts} onPick={onPick} />
        </View>
        <Button variant={unauthorized ? 'primary' : 'secondary'} onPress={onSignOut}><Text>{t('connect.repair')}</Text></Button>
      </ScrollView>
    </Screen>
  )
}

function NoWorkspaces({ onRetry, onSignOut }: { onRetry: () => void; onSignOut: () => void }) {
  const { t } = useI18n()
  return (
    <Screen>
      <View className="grow justify-center p-6 gap-3.5">
        <Text className="text-fg text-[22px] font-semibold">{t('connect.emptyTitle')}</Text>
        <Text className="text-fg-soft text-base leading-[20px]">{t('connect.emptyBody')}</Text>
        <Button variant="primary" onPress={onRetry}><Text>{t('common.retry')}</Text></Button>
        <Button onPress={onSignOut}><Text>{t('connect.repair')}</Text></Button>
      </View>
    </Screen>
  )
}

/** The time alone for today; what an earlier launch kept can be older. */
function sinceText(since: number) {
  const today = new Date(since).toDateString() === new Date().toDateString()
  return today ? formatTime(since) : `${formatDate(since)} ${formatTime(since)}`
}

interface StripProps {
  since: number
  session: MobileSession
  onRetry: () => Promise<void>
  onPick: (url: string) => Promise<boolean>
}

// Over the pages, which stay readable, while the plane does not answer. It takes the place
// of the status bar's area, so the page below moves by the strip's own line only.
function OfflineStrip({ since, session, onRetry, onPick }: StripProps) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const top = useTopInset()
  const [open, setOpen] = useState(false)
  const [trying, setTrying] = useState(false)
  const retry = async () => {
    setTrying(true)
    await onRetry()
    setTrying(false)
  }
  return (
    <>
      <Pressable
        accessibilityRole="button"
        accessibilityLiveRegion="polite"
        className="z-30 border-b border-line bg-panel2"
        style={{ paddingTop: top }}
        onPress={() => setOpen(true)}
      >
        <View className="h-8 flex-row items-center justify-center gap-2 px-4">
          <ActivityIndicator size="small" color={colors.muted} style={{ transform: [{ scale: 0.7 }] }} />
          <Text className="shrink text-xs text-fg-soft" numberOfLines={1}>
            {`${t('connect.reconnecting')} · ${t('connect.updatedAt', { time: sinceText(since) })}`}
          </Text>
          <Icon as={ChevronRight} size={13} className="text-muted" />
        </View>
      </Pressable>
      {open ? (
        <Dialog
          title={t('connect.offlineTitle')}
          onClose={() => setOpen(false)}
          footer={
            <>
              <Button variant="ghost" onPress={() => setOpen(false)}><Text>{t('common.close')}</Text></Button>
              <Button variant="primary" loading={trying} onPress={() => void retry()}><Text>{t('common.retry')}</Text></Button>
            </>
          }
        >
          <Text className="mb-3.5 text-base leading-[20px] text-fg-soft">{t('connect.offlineBody')}</Text>
          <HostList hosts={session.hosts} onPick={onPick} />
        </Dialog>
      ) : null}
    </>
  )
}
