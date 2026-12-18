import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, ScrollView, Text, TextInput, View } from 'react-native'
import { Button } from '../components/Button'
import { TerminalPanel } from '../components/TerminalPanel'
import { TandemeshClient, type TerminalSession, type Machine } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useSession } from '../lib/SessionContext'
import { canOpenTerminal, terminalEnded } from '../lib/terminal'
import { useTheme } from '../lib/theme'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useBottomInset } from '../components/Screen'

export function TerminalScreen() {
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
  const [cwd, setCwd] = useState(router.params?.cwd ?? '')
  const [opened, setOpened] = useState<{ terminal: TerminalSession; created: boolean }>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [reload, setReload] = useState(0)
  const bottom = useBottomInset()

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

  const open = async (previous?: TerminalSession) => {
    setBusy(true)
    setError('')
    try {
      const terminal = previous
        ? await client.createTerminal(previous.workspaceId, previous.machineId, previous.cwd ?? '')
        : await client.createTerminal(workspaceId, machine, cwd.trim())
      setOpened({ terminal, created: true })
    } catch (e) { setError(userFacingError(e, t)) }
    finally { setBusy(false) }
  }
  const close = async () => {
    if (!opened) return
    try {
      await client.closeTerminal(opened.terminal.id)
      if (id) router.back()
      else { setOpened(undefined); setReload((v) => v + 1) }
    } catch (e) { setError(userFacingError(e, t)) }
  }
  return (
    <View style={{ flex: 1, paddingBottom: bottom, backgroundColor: colors.bg }}>
      {error && <Text style={{ color: colors.err }}>{error}</Text>}
      {busy && <ActivityIndicator />}
      {opened ? (
        <TerminalPanel key={opened.terminal.id} initial={opened.terminal} created={opened.created}
          onClose={() => void close()} onReopen={() => { if (!busy) void open(opened.terminal) }} />
      ) : id ? <Button label={t('terminal.reconnect')} onPress={() => setReload((v) => v + 1)} /> : (
        <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={{ gap: 10, padding: 14 }}>
          <ScrollView horizontal contentContainerStyle={{ gap: 6 }}>
            {hosts.filter(canOpenTerminal).map((item) => (
              <Button key={item.id} label={item.name} variant={item.id === machine ? 'primary' : 'secondary'}
                onPress={() => { setMachine(item.id); setCwd('') }} />
            ))}
          </ScrollView>
          {!busy && !hosts.some(canOpenTerminal) && <Text style={{ color: colors.muted }}>{t('live.noHost')}</Text>}
          <TextInput value={cwd} onChangeText={setCwd} placeholder={t('live.chooseFolder')} placeholderTextColor={colors.muted}
            autoCorrect={false} autoCapitalize="none" style={{ color: colors.fg, padding: 10, borderRadius: 8, borderColor: colors.line, borderWidth: 1 }} />
          <Button label={t('terminal.create')} disabled={busy || !hosts.some((m) => m.id === machine && canOpenTerminal(m))}
            variant="primary" onPress={() => void open()} />
          {!busy && !sessions.length && <Text style={{ color: colors.muted }}>{t('terminal.empty')}</Text>}
          {sessions.map((session) => (
            <Button key={session.id} label={`${hosts.find((h) => h.id === session.machineId)?.name ?? session.machineId} · ${session.cwd || session.shell} · ${session.status}`}
              variant={terminalEnded(session) ? 'ghost' : 'secondary'} onPress={() => setOpened({ terminal: session, created: false })} />
          ))}
        </ScrollView>
      )}
    </View>
  )
}
