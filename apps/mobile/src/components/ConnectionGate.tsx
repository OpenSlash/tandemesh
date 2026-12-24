import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { AppState, ScrollView, StyleSheet, View } from 'react-native'
import type { Workspace } from '../lib/api'
import { connect, isUnauthorized, type Connected } from '../lib/connection'
import { wakeTailnet } from '../lib/tailnet'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { SessionContext } from '../lib/SessionContext'
import { withHost, type MobileSession } from '../lib/session'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
import { WorkspaceContext } from '../lib/WorkspaceContext'
import { HostList } from './HostList'
import { BrandLoader } from './BrandLoader'
import { Screen } from './Screen'
import { Button } from './ui/button'
import { Text } from './ui/text'

const RECONNECT_MS = 5000
// After this many failed retries (about half a minute) the failure screen takes over: it
// offers other addresses and pairing again, which the overlay cannot.
const MAX_RETRIES = 6
// A revoked token does not recover by retrying, but a single refusal is not proof of one:
// another network may have a different server at the plane's LAN address.
const MAX_REFUSALS = 2
// A quick reconnect after resume should not flash the overlay.
const OVERLAY_DELAY_MS = 300

type Phase = { kind: 'connecting' } | { kind: 'failed'; error: unknown } | { kind: 'ready' }

interface ConnectionValue {
  host: string
  hosts: string[]
  // Resolves true once the plane answered at url; it then becomes the active address.
  switchHost: (url: string) => Promise<boolean>
  // Screens call this when a request could not reach the plane at all.
  reportNetworkError: () => void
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

// Nothing past pairing renders until the plane answers, and every failure leaves a way out:
// retry, another address, or pairing again.
export function ConnectionGate({ session, onSessionChange, onSignOut, children }: Props) {
  const [phase, setPhase] = useState<Phase>({ kind: 'connecting' })
  const [workspaces, setWorkspaces] = useState<Workspace[]>([])
  const [selectedId, setSelectedId] = useState('')
  const [offline, setOffline] = useState(false)
  // Checking the connection again after the app comes back; covers the stale screen.
  const [resuming, setResuming] = useState(false)
  // The overlay is delayed, but terminal sockets must wait for wakeTailnet
  // and the address probe to replace any stale loopback ports immediately.
  const [routePending, setRoutePending] = useState(false)
  const failures = useRef(0)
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
    failures.current = 0
    setOffline(false)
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
          failures.current += 1
          if (failures.current >= (isUnauthorized(error) ? MAX_REFUSALS : MAX_RETRIES)) {
            failures.current = 0
            setOffline(false)
            setPhase({ kind: 'failed', error })
          } else setOffline(true)
        }),
    [reconnect],
  )

  const resume = useCallback(() => {
    const timer = setTimeout(() => setResuming(true), OVERLAY_DELAY_MS)
    void background().finally(() => {
      clearTimeout(timer)
      setResuming(false)
    })
  }, [background])

  useEffect(() => {
    start()
  }, [start])

  useEffect(() => {
    if (!offline) return
    const timer = setInterval(() => void background(), RECONNECT_MS)
    return () => clearInterval(timer)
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

  const reportNetworkError = useCallback(() => {
    if (phaseRef.current.kind === 'ready') setOffline(true)
  }, [])

  const connection = useMemo(
    () => ({ host: session.host, hosts: session.hosts, switchHost, reportNetworkError }),
    [session.host, session.hosts, switchHost, reportNetworkError],
  )
  const sessionValue = useMemo(
    () => ({ host: session.host, token: session.token, routePending, onSignOut }),
    [session.host, session.token, routePending, onSignOut],
  )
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
          <View style={styles.fill}>
            {children}
          </View>
          {offline || resuming ? <Reconnecting /> : null}
        </WorkspaceContext.Provider>
      </SessionContext.Provider>
    </ConnectionContext.Provider>
  )
}

function Connecting({ host }: { host: string }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const themed = useMemo(() => makeStyles(colors), [colors])
  return (
    <Screen>
      <View style={themed.center}>
        <BrandLoader />
        <Text style={[themed.body, themed.connecting]}>{t('connect.connecting')}</Text>
        <Text style={themed.muted}>{host}</Text>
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
  const { colors } = useTheme()
  const themed = useMemo(() => makeStyles(colors), [colors])
  const unauthorized = isUnauthorized(error)
  return (
    <Screen>
      <ScrollView contentContainerStyle={themed.content} keyboardShouldPersistTaps="handled">
        <Text style={themed.title}>{t(unauthorized ? 'connect.unauthorizedTitle' : 'connect.offlineTitle')}</Text>
        <Text style={themed.body}>{unauthorized ? t('connect.unauthorizedBody') : userFacingError(error, t)}</Text>
        <Button variant={unauthorized ? 'secondary' : 'primary'} onPress={onRetry}><Text>{t('common.retry')}</Text></Button>
        <View style={themed.card}>
          <HostList hosts={session.hosts} onPick={onPick} />
        </View>
        <Button variant={unauthorized ? 'primary' : 'secondary'} onPress={onSignOut}><Text>{t('connect.repair')}</Text></Button>
      </ScrollView>
    </Screen>
  )
}

function NoWorkspaces({ onRetry, onSignOut }: { onRetry: () => void; onSignOut: () => void }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const themed = useMemo(() => makeStyles(colors), [colors])
  return (
    <Screen>
      <View style={themed.content}>
        <Text style={themed.title}>{t('connect.emptyTitle')}</Text>
        <Text style={themed.body}>{t('connect.emptyBody')}</Text>
        <Button variant="primary" onPress={onRetry}><Text>{t('common.retry')}</Text></Button>
        <Button onPress={onSignOut}><Text>{t('connect.repair')}</Text></Button>
      </View>
    </Screen>
  )
}

// Covers the app while the connection is lost or being checked after it came back, so
// nobody acts on a screen whose data may be stale. Touches stop here.
function Reconnecting() {
  const { t } = useI18n()
  const { colors } = useTheme()
  const themed = useMemo(() => makeStyles(colors), [colors])
  return (
    <View style={[styles.overlay, themed.overlay]} accessibilityViewIsModal>
      <BrandLoader />
      <Text style={[themed.body, themed.connecting]}>{t('connect.reconnecting')}</Text>
    </View>
  )
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  overlay: { ...StyleSheet.absoluteFillObject, alignItems: 'center', justifyContent: 'center' },
})

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 10, padding: 24 },
    content: { flexGrow: 1, justifyContent: 'center', padding: 24, gap: 14 },
    title: { color: c.fg, fontSize: 22, fontWeight: '600' },
    body: { color: c.fgSoft, fontSize: font.base, lineHeight: 20 },
    connecting: { marginTop: 18 },
    // Opaque: the loader's cover around the fin is painted in this colour.
    overlay: { backgroundColor: c.bg },
    muted: { color: c.muted, fontSize: font.sm },
    card: { borderRadius: 12, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 14 },
  })
