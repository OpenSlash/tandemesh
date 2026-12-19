import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, Platform, RefreshControl, ScrollView, Text, TextInput, useWindowDimensions, View } from 'react-native'
import { Button } from '../components/Button'
import { TerminalRow } from '../components/TerminalRow'
import { TerminalPanel } from '../components/TerminalPanel'
import { TandemeshClient, type TerminalSession, type Machine, type RuntimeCatalogEntry } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useSession } from '../lib/SessionContext'
import { loadPreference, savePreference } from '../lib/preferences'
import { canOpenTerminal } from '../lib/terminal'
import { terminalCLIs, terminalGroups } from '../lib/terminalList'
import { useTheme } from '../lib/theme'
import { useWorkspace } from '../lib/WorkspaceContext'
import { terminalKeyInset, useLayout } from '../lib/layout'
import { useBottomInset, useSideInsets } from '../components/Screen'

export function TerminalScreen({ focused }: { focused: boolean }) {
  const { host, token } = useSession()
  const client = useMemo(() => new TandemeshClient(host, token), [host, token])
  const { colors } = useTheme()
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const router = useRouter()
  const id = router.params?.id
  const workspaceId = router.params?.workspaceId || workspace.id
  const [sessions, setSessions] = useState<TerminalSession[]>([])
  const [hosts, setHosts] = useState<Machine[]>([])
  const [machine, setMachine] = useState(router.params?.machineId ?? '')
  const [catalog, setCatalog] = useState<RuntimeCatalogEntry[]>([])
  const [runtime, setRuntime] = useState('')
  const target = hosts.find((h) => h.id === machine)
  const choices = terminalCLIs(target, catalog)
  const selected = choices.find((choice) => choice.id === runtime)
  const groups = useMemo(() => terminalGroups(sessions, hosts), [sessions, hosts])
  const [cwd, setCwd] = useState(router.params?.cwd ?? '')
  const { width, height } = useWindowDimensions()
  // Deep links represent one specific terminal. Only list-based navigation can
  // switch sessions in place. A sideways phone still needs all its height.
  const wide = !id && width >= 760 && height >= 500
  const [sidebar, setSidebar] = useState(false)
  const [opened, setOpened] = useState<{ terminal: TerminalSession; created: boolean }>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [reload, setReload] = useState(0)
  const bottom = useBottomInset()
  const { right } = useSideInsets()
  const { compactRail } = useLayout()
  const keyInset = terminalKeyInset(Platform.OS === 'android' && Platform.Version < 30, compactRail, right)

  const recentKey = `terminal.recent.${workspaceId}`
  const [recent, setRecent] = useState('')
  const last = sessions.find(item => item.id === recent)
  useEffect(() => {
    let cancelled = false
    if (opened) {
      setRecent(opened.terminal.id)
      void savePreference(recentKey, opened.terminal.id)
    } else {
      void loadPreference(recentKey).then(value => { if (!cancelled) setRecent(value ?? '') })
    }
    return () => { cancelled = true }
  }, [opened, recentKey])
  useEffect(() => {
    let cancelled = false
    void loadPreference('terminal.sidebar').then(value => { if (!cancelled && value === '1') setSidebar(true) })
    return () => { cancelled = true }
  }, [])

  // Catalog availability must not delay or block an ordinary shell.
  useEffect(() => {
    if (id) return
    let stopped = false
    client.runtimeCatalog().then((data) => {
      if (!stopped) setCatalog(data.items ?? [])
    }).catch(() => { if (!stopped) setCatalog([]) })
    return () => { stopped = true }
  }, [client, id, reload])

  useEffect(() => {
    let stopped = false
    setBusy(true)
    setError('')
    const load = async () => {
      if (id) {
        const terminal = await client.terminal(id)
        if (!stopped) setOpened({ terminal, created: false })
        return
      }
      const [list, machines] = await Promise.all([client.terminals(workspaceId), client.machines()])
      if (stopped) return
      const items = machines.items ?? []
      setHosts(items)
      setSessions(list.items ?? [])
      setMachine((current) => current || items.find(canOpenTerminal)?.id || '')
    }
    load().catch((e) => { if (!stopped) setError(userFacingError(e, t)) })
      .finally(() => { if (!stopped) setBusy(false) })
    return () => { stopped = true }
  }, [client, workspaceId, id, reload, t])

  const refresh = () => {
    setRuntime('')
    setReload((v) => v + 1)
  }
  const leave = () => {
    if (id) router.back()
    else { setOpened(undefined); refresh() }
  }
  const open = async (previous?: TerminalSession) => {
    if (busy || (!previous && (!target || !canOpenTerminal(target) || (runtime && !selected)))) return
    setBusy(true)
    setError('')
    try {
      const terminal = previous
        ? await client.createTerminal(previous.workspaceId, previous.machineId, previous.cwd ?? '')
        : await client.createTerminal(workspaceId, machine, cwd.trim(), selected?.shell)
      setOpened({ terminal, created: true })
    } catch (e) { setError(userFacingError(e, t)) }
    finally { setBusy(false) }
  }
  const close = async () => {
    if (!opened) return
    try {
      await client.closeTerminal(opened.terminal.id)
      leave()
    } catch (e) { setError(userFacingError(e, t)) }
  }
  const rows = groups.map((group) => (
    <View key={group.id} style={{ gap: 6 }}>
      <Text numberOfLines={1} style={{ color: colors.muted, fontWeight: '600', marginTop: 8 }}>{group.name} · {group.rows.length}</Text>
      {group.rows.map((session) => (
        <TerminalRow key={session.id} session={session} selected={opened?.terminal.id === session.id}
          onOpen={() => {
            if (!busy && opened?.terminal.id !== session.id) setOpened({ terminal: session, created: false })
          }} />
      ))}
    </View>
  ))
  return (
    <View style={{ flex: 1, paddingBottom: bottom, backgroundColor: colors.bg }}>
      {error && <Text style={{ color: colors.err }}>{error}</Text>}
      {busy && !opened && <ActivityIndicator />}
      {opened ? (
        <View style={{ flex: 1, flexDirection: 'row' }}>
          {wide && sidebar && (
            <ScrollView style={{ width: 216, flexGrow: 0 }} contentContainerStyle={{ gap: 8, padding: 8 }}
              keyboardShouldPersistTaps="always" refreshControl={<RefreshControl refreshing={busy} onRefresh={refresh} enabled={!busy} />}>
              {rows}
            </ScrollView>
          )}
          <TerminalPanel keyInset={keyInset} focused={focused} key={opened.terminal.id} initial={opened.terminal} created={opened.created}
            sidebar={wide ? { open: sidebar, toggle: () => {
              if (!sidebar) setReload((n) => n + 1)
              void savePreference('terminal.sidebar', sidebar ? '0' : '1')
              setSidebar(!sidebar)
            } } : undefined}
            onList={id ? undefined : leave} onClose={() => void close()} onReopen={() => { if (!busy) void open(opened.terminal) }} />
        </View>
      ) : id ? <Button label={t('terminal.reconnect')} onPress={() => setReload((v) => v + 1)} /> : (
        <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={{ gap: 10, padding: 14 }}
          refreshControl={<RefreshControl refreshing={busy} onRefresh={refresh} enabled={!busy} />}>
          {last && <Button label={`${t('flow.recent')} · ${last.shell} · ${last.id.slice(-6)}`} onPress={() => setOpened({ terminal: last, created: false })} />}
          <Text style={{ color: colors.muted }}>{t('live.hostLabel')}</Text>
          <ScrollView horizontal contentContainerStyle={{ gap: 6 }}>
            {hosts.filter(canOpenTerminal).map((item) => (
              <Button key={item.id} label={item.name} variant={item.id === machine ? 'primary' : 'secondary'}
                onPress={() => { if (item.id !== machine) { setMachine(item.id); setCwd(''); setRuntime('') } }} />
            ))}
          </ScrollView>
          {!busy && !hosts.some(canOpenTerminal) && <Text style={{ color: colors.muted }}>{t('live.noHost')}</Text>}
          {choices.length > 0 && <ScrollView horizontal keyboardShouldPersistTaps="handled" contentContainerStyle={{ gap: 6 }}>
            <Button size="sm" label={t('terminal.shell')} variant={!runtime ? 'primary' : 'secondary'} onPress={() => setRuntime('')} />
            {choices.map((cli) => <Button key={cli.id} size="sm" label={cli.name}
              variant={runtime === cli.id ? 'primary' : 'secondary'} onPress={() => setRuntime(cli.id)} />)}
          </ScrollView>}
          <TextInput value={cwd} onChangeText={setCwd} placeholder={t('live.chooseFolder')} placeholderTextColor={colors.muted}
            autoCorrect={false} autoCapitalize="none" style={{ color: colors.fg, padding: 10, borderRadius: 8, borderColor: colors.line, borderWidth: 1 }} />
          <Button label={selected ? t('terminal.launch', { name: selected.name }) : t('terminal.create')}
            disabled={busy || !target || !canOpenTerminal(target) || (!!runtime && !selected)}
            variant="primary" onPress={() => void open()} />
          {!busy && !sessions.length && <Text style={{ color: colors.muted }}>{t('terminal.empty')}</Text>}
          {rows}
        </ScrollView>
      )}
    </View>
  )
}
