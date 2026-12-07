import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { ActivityIndicator, AppState, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native'
import type { Workspace } from '../lib/api'
import { connect, isUnauthorized, type Connected } from '../lib/connection'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { SessionContext } from '../lib/SessionContext'
import { withHost, type MobileSession } from '../lib/session'
import { useTheme, tint, type ThemeColors } from '../lib/theme'
import { WorkspaceContext } from '../lib/WorkspaceContext'
import { HostList } from './HostList'
import { Screen, useTopInset } from './Screen'
import { Button } from './Button'

const RECONNECT_MS = 15000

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
    setWorkspaces(connected.workspaces)
    setSelectedId((id) =>
      connected.workspaces.some((item) => item.id === id) ? id : connected.workspaces[0]?.id ?? '',
    )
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

  // A revoked token will not recover by retrying, so it goes straight to the failure screen.
  const background = useCallback(() => {
    reconnect().catch((error: unknown) => {
      if (isUnauthorized(error)) setPhase({ kind: 'failed', error })
      else setOffline(true)
    })
  }, [reconnect])

  useEffect(() => {
    start()
  }, [start])

  useEffect(() => {
    if (!offline) return
    const timer = setInterval(background, RECONNECT_MS)
    return () => clearInterval(timer)
  }, [offline, background])

  useEffect(() => {
    // The network often changes while the app is in the background.
    const subscription = AppState.addEventListener('change', (state) => {
      if (state !== 'active') return
      if (phaseRef.current.kind === 'failed') start()
      else if (phaseRef.current.kind === 'ready') background()
    })
    return () => subscription.remove()
  }, [start, background])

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
    () => ({ host: session.host, token: session.token, onSignOut }),
    [session.host, session.token, onSignOut],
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
          {/* Keyed by host: screens build their API client once, so a new address remounts them. */}
          <View style={styles.fill} key={session.host}>
            {children}
          </View>
          {offline ? <OfflineBanner onPress={background} /> : null}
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
        <ActivityIndicator color={colors.accent} />
        <Text style={themed.body}>{t('connect.connecting')}</Text>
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
        {unauthorized ? null : (
          <>
            <Button label={t('common.retry')} variant="primary" onPress={onRetry} />
            <View style={themed.card}>
              <HostList hosts={session.hosts} onPick={onPick} />
            </View>
          </>
        )}
        <Button label={t('connect.repair')} variant={unauthorized ? 'primary' : 'secondary'} onPress={onSignOut} />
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
        <Button label={t('common.retry')} variant="primary" onPress={onRetry} />
        <Button label={t('connect.repair')} onPress={onSignOut} />
      </View>
    </Screen>
  )
}

function OfflineBanner({ onPress }: { onPress: () => void }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const themed = useMemo(() => makeStyles(colors), [colors])
  const top = useTopInset()
  return (
    <View pointerEvents="box-none" style={[styles.banner, { paddingTop: top }]}>
      <Pressable style={themed.bannerBody} onPress={onPress}>
        <Text style={themed.bannerText}>{t('connect.banner')}</Text>
      </Pressable>
    </View>
  )
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  banner: { position: 'absolute', top: 0, left: 0, right: 0 },
})

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 10, padding: 24 },
    content: { flexGrow: 1, justifyContent: 'center', padding: 24, gap: 14 },
    title: { color: c.fg, fontSize: 22, fontWeight: '600' },
    body: { color: c.fgSoft, fontSize: 14, lineHeight: 20 },
    muted: { color: c.muted, fontSize: 12 },
    card: { borderRadius: 12, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 14 },
    bannerBody: {
      marginHorizontal: 12,
      marginTop: 6,
      borderRadius: 8,
      borderWidth: 1,
      borderColor: tint(c.err, 0.35),
      backgroundColor: tint(c.err, 0.12),
      paddingHorizontal: 12,
      paddingVertical: 8,
    },
    bannerText: { color: c.err, fontSize: 12, textAlign: 'center' },
  })
