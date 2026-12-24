import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, Platform, RefreshControl, ScrollView, useWindowDimensions, View } from 'react-native'
import { Button } from '../components/ui/button'
import { Text } from '../components/ui/text'
import { TerminalRow } from '../components/TerminalRow'
import { TerminalPanel } from '../components/TerminalPanel'
import { TandemeshClient, type TerminalSession, type Machine } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useSession } from '../lib/SessionContext'
import { loadPreference, savePreference } from '../lib/preferences'
import { terminalGroups } from '../lib/terminalList'
import { font } from '../lib/font'
import { useTheme } from '../lib/theme'
import { useWorkspace } from '../lib/WorkspaceContext'
import { terminalKeyInset, useLayout } from '../lib/layout'
import { useBottomInset, useSideInsets } from '../components/Screen'

/**
 * One terminal. Terminals are listed and started from Direct, with the
 * conversations on the same machines; a wide screen also lists them beside
 * the terminal, to switch in place.
 */
export function TerminalScreen({ focused }: { focused: boolean }) {
  const { host, token } = useSession()
  const client = useMemo(() => new TandemeshClient(host, token), [host, token])
  const { colors } = useTheme()
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const router = useRouter()
  const id = router.params?.id ?? ''
  const workspaceId = router.params?.workspaceId || workspace.id
  const [sessions, setSessions] = useState<TerminalSession[]>([])
  const [hosts, setHosts] = useState<Machine[]>([])
  const groups = useMemo(() => terminalGroups(sessions, hosts), [sessions, hosts])
  const { width, height } = useWindowDimensions()
  // A sideways phone still needs all its height.
  const wide = width >= 760 && height >= 500
  const [sidebar, setSidebar] = useState(false)
  const [opened, setOpened] = useState<{ terminal: TerminalSession; created: boolean }>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [reload, setReload] = useState(0)
  const [attempt, setAttempt] = useState(0)
  const bottom = useBottomInset()
  const { right } = useSideInsets()
  const { compactRail } = useLayout()
  const keyInset = terminalKeyInset(Platform.OS === 'android' && Platform.Version < 30, compactRail, right)

  useEffect(() => {
    let cancelled = false
    void loadPreference('terminal.sidebar').then(value => { if (!cancelled && value === '1') setSidebar(true) })
    return () => { cancelled = true }
  }, [])

  useEffect(() => {
    let stopped = false
    setBusy(true)
    setError('')
    client.terminal(id)
      // Direct passes created for a terminal it has just started, which then takes the keyboard.
      .then((terminal) => { if (!stopped) setOpened({ terminal, created: router.params?.created === '1' }) })
      .catch((e) => { if (!stopped) setError(userFacingError(e, t)) })
      .finally(() => { if (!stopped) setBusy(false) })
    return () => { stopped = true }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [client, id, attempt, t])

  // The list beside the terminal; only a wide screen shows it.
  useEffect(() => {
    if (!wide || !sidebar) return
    let stopped = false
    Promise.all([client.terminals(workspaceId), client.machines()])
      .then(([list, machines]) => {
        if (stopped) return
        setSessions(list.items ?? [])
        setHosts(machines.items ?? [])
      })
      .catch((e) => { if (!stopped) setError(userFacingError(e, t)) })
    return () => { stopped = true }
  }, [client, workspaceId, wide, sidebar, reload, t])

  const reopen = async (previous: TerminalSession) => {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      const terminal = await client.createTerminal(previous.workspaceId, previous.machineId, previous.cwd ?? '')
      setOpened({ terminal, created: true })
    } catch (e) { setError(userFacingError(e, t)) }
    finally { setBusy(false) }
  }
  const close = async () => {
    if (!opened) return
    try {
      await client.closeTerminal(opened.terminal.id)
      router.back()
    } catch (e) { setError(userFacingError(e, t)) }
  }

  return (
    <View style={{ flex: 1, paddingBottom: bottom, backgroundColor: colors.bg }}>
      {error ? <Text style={{ color: colors.err, padding: 12 }}>{error}</Text> : null}
      {opened ? (
        <View style={{ flex: 1, flexDirection: 'row' }}>
          {wide && sidebar && (
            <ScrollView style={{ width: 216, flexGrow: 0, borderRightWidth: 1, borderRightColor: colors.line }}
              contentContainerStyle={{ gap: 2, padding: 8 }} keyboardShouldPersistTaps="always"
              refreshControl={<RefreshControl refreshing={false} onRefresh={() => setReload((n) => n + 1)} />}>
              {groups.map((group) => (
                <View key={group.id} style={{ gap: 2 }}>
                  <Text numberOfLines={1} style={{ color: colors.muted, fontSize: font.xs, fontWeight: '600', letterSpacing: 0.6,
                    textTransform: 'uppercase', paddingHorizontal: 8, paddingTop: 10, paddingBottom: 4 }}>{group.name}</Text>
                  {group.rows.map((session) => (
                    <TerminalRow key={session.id} session={session} selected={opened.terminal.id === session.id}
                      onOpen={() => {
                        if (!busy && opened.terminal.id !== session.id) setOpened({ terminal: session, created: false })
                      }} />
                  ))}
                </View>
              ))}
            </ScrollView>
          )}
          <TerminalPanel keyInset={keyInset} focused={focused} key={opened.terminal.id} initial={opened.terminal} created={opened.created}
            sidebar={wide ? { open: sidebar, toggle: () => {
              void savePreference('terminal.sidebar', sidebar ? '0' : '1')
              setSidebar(!sidebar)
            } } : undefined}
            onClose={() => void close()} onReopen={() => void reopen(opened.terminal)} />
        </View>
      ) : busy ? (
        <View style={{ flex: 1, alignItems: 'center', justifyContent: 'center' }}><ActivityIndicator color={colors.muted} /></View>
      ) : (
        <View style={{ padding: 14 }}><Button onPress={() => setAttempt((v) => v + 1)}><Text>{t('terminal.reconnect')}</Text></Button></View>
      )}
    </View>
  )
}
