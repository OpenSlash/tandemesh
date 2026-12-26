import { useContext, useEffect, useMemo, useRef, useState } from 'react'
import { ActivityIndicator, Alert, Pressable, RefreshControl, StyleSheet, View } from 'react-native'
import { Screen } from '../components/Screen'
import { useTheme } from '../lib/theme'
import { TandemeshClient, type Conversation, type DirectTransport, type DirectoryListing, type HistoryEntry, type LiveHost, type Machine, type RuntimeCatalogEntry, type TerminalSession, type WorkState } from '../lib/api'
import { directRuntimes, directSelection, matchingHistory } from '../lib/direct'
import { ChevronRight, CornerLeftUp, Folder, SquareTerminal, Plus, RotateCcw } from 'lucide-react-native'
import { Icon } from '../components/ui/icon'
import { SwipeList, SwipeRow } from '../components/SwipeRow'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { formatDate, formatTime, useI18n } from '../lib/i18n'
import { userFacingError } from '../lib/errors'
import { useRouter } from '../lib/RouterContext'
import { Button } from '../components/ui/button'
import { Text } from '../components/ui/text'
import { Checkbox } from '../components/ui/checkbox'
import { Dialog } from '../components/ui/dialog'
import { NavTabs } from '../components/ui/nav-tabs'
import { Option } from '../components/ui/option'
import { Segmented } from '../components/ui/segmented'
import { TextField } from '../components/ui/text-field'
import { field } from '../components/ui/input'
import { TopBar } from '../components/TopBar'
import { MetaText, Row, SectionHeader } from '../components/ui/row'
import { MachineSelect, OsIcon, registryIds, RuntimeIcon, RuntimeSelect, StatusDot } from '../components/HostIcons'
import { Picker } from '../components/ui/select'
import { terminalStateLabels, terminalTone } from '../components/TerminalRow'
import { TerminalSupport } from '../lib/TerminalSupport'
import { canOpenTerminal, terminalEnded } from '../lib/terminal'
import { terminalCLIs, terminalSummary } from '../lib/terminalList'
import { cn } from '../lib/utils'

type CreateKind = 'conversation' | 'terminal'

// Work states a row names; working and waiting come with the conversation itself.
const NOTED = ['input', 'paused', 'completed', 'failed'] as const

/**
 * Direct: live conversations with an agent on one of your machines, and the
 * terminals on the same machines, across every workspace, since a machine is
 * not one workspace's.
 */
export function DirectScreen() {
  const supportsTerminal = useContext(TerminalSupport)
  const { host, token } = useSession()
  // New conversations go to the current workspace; the list shows every workspace's.
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [conversations, setConversations] = useState<Conversation[]>([])
  const [hosts, setHosts] = useState<Machine[]>([])
  const [liveHosts, setLiveHosts] = useState<LiveHost[]>([])
  const [terminals, setTerminals] = useState<TerminalSession[]>([])
  const [outcomes, setOutcomes] = useState<Map<string, WorkState['state']>>(new Map())
  const [catalog, setCatalog] = useState<RuntimeCatalogEntry[] | null>(null)
  const [kind, setKind] = useState<CreateKind>('conversation')
  const [terminalCLI, setTerminalCLI] = useState('')
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [error, setError] = useState('')
  const [createOpen, setCreateOpen] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [historyItems, setHistoryItems] = useState<HistoryEntry[]>([])
  const [historyLoading, setHistoryLoading] = useState(false)
  const [resumingId, setResumingId] = useState('')
  const resuming = useRef(false)
  const [machineId, setMachineId] = useState('')
  const [runtimeId, setRuntimeId] = useState('')
  const [transport, setTransport] = useState<DirectTransport | 'auto'>('auto')
  const folderRequest = useRef(0)
  const [title, setTitle] = useState('')
  const [isolated, setIsolated] = useState(false)
  const [cwd, setCwd] = useState('')
  const [folderOpen, setFolderOpen] = useState(false)
  const [folder, setFolder] = useState<DirectoryListing | null>(null)
  const [folderLoading, setFolderLoading] = useState(false)
  const [creating, setCreating] = useState(false)
  const [openingId, setOpeningId] = useState('')

  const load = async () => {
    try {
      const [result, machineResult, liveResult, terminalResult, attention] = await Promise.all([
        client.conversations('all'),
        client.machines(),
        client.liveHosts(),
        // A plane without terminals still lists its conversations.
        supportsTerminal ? client.terminals().catch(() => ({ items: [] as TerminalSession[] })) : { items: [] },
        // Older planes have no work list; rows then show activity alone.
        client.attention().catch(() => ({ work: [] as WorkState[] })),
      ])
      setConversations(result.items)
      setHosts(machineResult.items)
      setLiveHosts(liveResult.items)
      setTerminals(terminalResult.items ?? [])
      setOutcomes(new Map((attention.work ?? []).filter((w) => w.kind === 'conversation').map((w) => [w.id, w.state])))
      setError('')
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setLoading(false)
      setRefreshing(false)
    }
  }

  useEffect(() => {
    setLoading(true)
    void load()
    // Each conversation's status (working, waiting on an approval) changes by the second.
    const timer = setInterval(() => void load(), 5000)
    return () => clearInterval(timer)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [client])

  // Which CLIs a terminal can start; only the terminal tab needs them, and a shell never waits on them.
  useEffect(() => {
    if (!createOpen || kind !== 'terminal' || catalog) return
    let stopped = false
    client.runtimeCatalog()
      .then((data) => { if (!stopped) setCatalog(data.items ?? []) })
      .catch(() => { if (!stopped) setCatalog([]) })
    return () => { stopped = true }
  }, [client, createOpen, kind, catalog])

  const selectMachine = (machine?: Machine) => {
    folderRequest.current++
    setFolderOpen(false)
    setFolderLoading(false)
    setMachineId(machine?.id ?? '')
    setRuntimeId(directRuntimes(machine)[0]?.id ?? '')
    setTransport('auto')
    setTerminalCLI('')
    setIsolated(false)
    setCwd('')
    setFolder(null)
    setHistoryItems([])
  }

  const eligibleFor = (next: CreateKind) => hosts.filter((machine) =>
    next === 'terminal' ? canOpenTerminal(machine) : machine.status === 'online' && directRuntimes(machine).length > 0)
  const machines = eligibleFor(kind)
  /** Opens the new-item dialog, on a given machine and folder when they can take it. */
  const openCreate = (next: CreateKind, preset?: { machineId: string; cwd?: string }) => {
    const eligible = eligibleFor(next)
    setKind(next)
    selectMachine(eligible.find((machine) => machine.id === preset?.machineId) ?? eligible[0])
    if (preset?.cwd && eligible.some((machine) => machine.id === preset.machineId)) setCwd(preset.cwd)
    setCreateOpen(true)
  }
  const switchKind = (next: CreateKind) => {
    if (next === kind) return
    const eligible = eligibleFor(next)
    setKind(next)
    if (!eligible.some((machine) => machine.id === machineId)) selectMachine(eligible[0])
  }
  const runtimeRegistry = useMemo(() => registryIds(hosts), [hosts])

  const selectedMachine = machines.find((machine) => machine.id === machineId)
  const runtimeOptions = directRuntimes(selectedMachine)
  const selectedRuntime = runtimeOptions.find((runtime) => runtime.id === runtimeId)
  const protocols = selectedRuntime?.directTransports ?? []
  const { mode: selectedMode, resolved } = directSelection(protocols, transport)
  useEffect(() => {
    if (transport !== selectedMode) setTransport(selectedMode)
  }, [transport, selectedMode])
  const canImport = !((runtimeId === 'codex' || runtimeId === 'claude') && resolved === 'acp') &&
    !(resolved === 'acp' && selectedRuntime?.loadSession === false)
  const protocolName = (mode: DirectTransport) => t(mode === 'native' ? 'live.native' : 'live.acp')
  const programs = terminalCLIs(selectedMachine, catalog ?? [])
  const program = programs.find((item) => item.id === terminalCLI)

  const startConversation = (body: { title: string; cwd: string; runtimeId: string; backendSessionId?: string }) =>
    client.openConversation({
      workspaceId: workspace.id, machineId, provider: body.runtimeId, ...body,
      // CLI history IDs belong to the original CLI, not an optional ACP adapter.
      ...(resolved && !body.backendSessionId ? { transport: resolved } : {}),
    }, isolated && !body.backendSessionId)

  const create = async () => {
    if (!selectedRuntime) return
    setCreating(true)
    try {
      const conversation = await startConversation({ runtimeId, cwd, title: title.trim() || `${selectedRuntime?.name ?? runtimeId} chat` })
      setCreateOpen(false)
      setTitle('')
      router.navigate('Conversation', { id: conversation.id })
      await load()
    } catch (nextError) {
      const message = userFacingError(nextError, t)
      setError(message)
      Alert.alert(t('live.startFailed'), message)
    } finally {
      setCreating(false)
    }
  }

  const createTerminal = async () => {
    if (!selectedMachine || (terminalCLI && !program)) return
    setCreating(true)
    try {
      const terminal = await client.createTerminal(workspace.id, machineId, cwd.trim(), program?.shell)
      setCreateOpen(false)
      router.navigate('Terminal', { id: terminal.id, workspaceId: terminal.workspaceId, created: '1' })
      await load()
    } catch (nextError) {
      const message = userFacingError(nextError, t)
      setError(message)
      Alert.alert(t('live.startFailed'), message)
    } finally {
      setCreating(false)
    }
  }

  const closeTerminal = (terminal: TerminalSession) => {
    Alert.alert(t('live.closeTerminal'), t('terminal.confirmClose'), [
      { text: t('common.cancel'), style: 'cancel' },
      {
        text: t('terminal.close'),
        style: 'destructive',
        onPress: async () => {
          try {
            await client.closeTerminal(terminal.id)
            await load()
          } catch (nextError) {
            setError(userFacingError(nextError, t))
          }
        },
      },
    ])
  }

  const openFolder = async (path: string) => {
    if (!machineId) return
    const request = ++folderRequest.current
    setFolderOpen(true)
    setFolderLoading(true)
    try {
      const listing = await client.directories(path, machineId)
      if (request === folderRequest.current) setFolder(listing)
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      if (request === folderRequest.current) setFolderLoading(false)
    }
  }

  const disconnect = (conversation: Conversation) => {
    Alert.alert(t('live.disconnectTitle'), conversation.title, [
      { text: t('common.cancel'), style: 'cancel' },
      {
        text: t('live.disconnect'),
        style: 'destructive',
        onPress: async () => {
          try {
            await client.disconnectConversation(conversation.id)
            await load()
          } catch (nextError) {
            setError(userFacingError(nextError, t))
          }
        },
      },
    ])
  }

  const remove = (conversation: Conversation) => {
    Alert.alert(t('live.deleteTitle'), conversation.title, [
      { text: t('common.cancel'), style: 'cancel' },
      {
        text: t('common.delete'),
        style: 'destructive',
        onPress: async () => {
          try {
            await client.deleteConversation(conversation.id)
            await load()
          } catch (nextError) {
            setError(userFacingError(nextError, t))
          }
        },
      },
    ])
  }

  const openConversation = async (conversation: Conversation) => {
    setOpeningId(conversation.id)
    if (conversation.status === 'disconnected' && conversation.backendSessionId) {
      try {
        await client.resumeConversation(conversation.id)
        await load()
      } catch (nextError) {
        const message = userFacingError(nextError, t)
        setError(/in use by another Codex client/i.test(message) ? t('live.sessionLocked') : message)
      }
    }
    router.navigate('Conversation', { id: conversation.id })
    setTimeout(() => setOpeningId(''), 600)
  }

  useEffect(() => {
    if (!historyOpen || !machineId) return
    let cancelled = false
    let timer: ReturnType<typeof setTimeout> | undefined
    setHistoryLoading(true)
    setHistoryItems([])
    const refresh = async (remaining: number) => {
      try {
        const result = await client.history(machineId, folderOf(cwd) ?? '')
        if (cancelled) return
        setHistoryItems(matchingHistory(result.items, machineId, cwd, runtimeId))
        if (result.refreshing && remaining > 0) {
          timer = setTimeout(() => void refresh(remaining - 1), 2000)
          return
        }
      } catch (nextError) {
        if (cancelled) return
        setError(userFacingError(nextError, t))
      }
      setHistoryLoading(false)
    }
    void refresh(6)
    return () => {
      cancelled = true
      if (timer !== undefined) clearTimeout(timer)
    }
  }, [client, historyOpen, machineId, cwd, runtimeId, t])

  const resumeHistory = async (entry: HistoryEntry) => {
    // Starting takes seconds, and every request starts a conversation of its own.
    if (resuming.current) return
    resuming.current = true
    setResumingId(entry.id)
    try {
      const conversation = await startConversation({ runtimeId: entry.agent, cwd: entry.cwd, title: entry.title, backendSessionId: entry.id })
      setHistoryOpen(false)
      setCreateOpen(false)
      setOpeningId(conversation.id)
      router.navigate('Conversation', { id: conversation.id })
      setTimeout(() => setOpeningId(''), 600)
      await load()
    } catch (nextError) {
      const raw = userFacingError(nextError, t)
      const message = /in use by another Codex client/i.test(raw) ? t('live.sessionLocked') : raw
      setError(message)
      Alert.alert(t('live.startFailed'), message)
    } finally {
      resuming.current = false
      setResumingId('')
    }
  }

  // As the desktop: running terminals sit with their machine's conversations; a terminal of
  // an agent session is listed with that session until it is archived.
  const groups = useMemo(() => {
    const map = new Map<string, { conversations: Conversation[]; terminals: TerminalSession[] }>()
    const group = (key: string) => {
      const found = map.get(key) ?? { conversations: [], terminals: [] }
      map.set(key, found)
      return found
    }
    for (const conversation of conversations) group(conversation.machineId || '-').conversations.push(conversation)
    for (const terminal of terminals) {
      if ((!terminal.agentSessionId || terminal.sessionArchived) && !terminalEnded(terminal)) group(terminal.machineId || '-').terminals.push(terminal)
    }
    return [...map.entries()]
  }, [conversations, terminals])
  const openTerminal = (terminal: TerminalSession) =>
    router.navigate('Terminal', { id: terminal.id, workspaceId: terminal.workspaceId })
  const folderOf = (path?: string) => path?.split(/[\\/]/).filter(Boolean).pop()

  return (
    <Screen>
      <TopBar
        actions={
          <Button variant="ghost" size="icon" accessibilityLabel={t('live.newTitle')} onPress={() => openCreate('conversation')}>
            <Icon as={Plus} size={21} strokeWidth={1.8} className="text-fg-soft" />
          </Button>
        }
      >
        <View className="flex-1 justify-center">
          <Text className="text-fg text-lg font-bold">{t('tabs.direct')}</Text>
        </View>
      </TopBar>

      {loading ? (
        <View className="flex-1 items-center justify-center p-6">
          <ActivityIndicator color={colors.muted} />
        </View>
      ) : (
        <SwipeList
          data={groups}
          keyExtractor={([key]) => key}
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
          renderItem={({ item: [groupMachineId, { conversations: items, terminals: groupTerminals }] }) => {
            const machine = hosts.find((entry) => entry.id === groupMachineId)
            return (
              <View>
                <SectionHeader
                  trailing={<StatusDot tone={machine?.status === 'online' ? 'ok' : 'off'} />}
                >
                  <OsIcon labels={machine?.labels} size={12} />
                  <Text className="shrink text-muted text-xs font-semibold tracking-[0.6px] uppercase" numberOfLines={1}>
                    {machine?.name ?? (groupMachineId === '-' ? t('live.hostLabel') : groupMachineId)}
                  </Text>
                </SectionHeader>
                {items.map((conversation) => {
                  const runtime = machine?.runtimeDetails?.find((entry) => entry.id === conversation.runtimeId)
                  // Planes before activity reporting leave online unset; the live host list says it then.
                  const online = conversation.online ?? liveHosts.some((entry) => entry.id === conversation.hostId)
                  const recoverable = conversation.status === 'disconnected' && Boolean(conversation.backendSessionId)
                  const live = online && conversation.status === 'active'
                  const activity = live ? conversation.activity : undefined
                  // What the last turn ended in, or a request beyond an approval.
                  const outcome = live && !activity ? outcomes.get(conversation.id) : undefined
                  const noted = NOTED.find((state) => state === outcome)
                  const statusText = noted ? t(`work.${noted}`) :
                    conversation.status === 'closed'
                      ? t('live.statusClosed')
                      : activity === 'waiting'
                        ? t('live.activityWaiting')
                        : activity === 'working'
                          ? t('live.activityWorking')
                          : live
                            ? t('live.activityIdle')
                            : recoverable
                              ? t('live.statusRecoverable')
                              : t('live.statusOffline')
                  const folderName = folderOf(conversation.cwd)
                  return (
                    <SwipeRow
                      key={conversation.id}
                      actions={[
                        ...(supportsTerminal && conversation.machineId ? [{
                          label: t('terminal.title'),
                          color: colors.info,
                          onPress: () => openCreate('terminal', { machineId: conversation.machineId, cwd: conversation.cwd }),
                        }] : []),
                        recoverable
                          ? { label: t('live.resume'), color: colors.info, onPress: () => void openConversation(conversation) }
                          : { label: t('live.disconnect'), color: colors.warn, onPress: () => disconnect(conversation) },
                        { label: t('common.delete'), color: colors.err, onPress: () => remove(conversation) },
                      ]}
                    >
                      <Row
                        title={conversation.title}
                        onPress={() => void openConversation(conversation)}
                        leading={
                          <RuntimeIcon
                            registryId={runtime?.registryId}
                            name={runtime?.name ?? conversation.runtimeId}
                            size={16}
                          />
                        }
                        meta={
                          <>
                            <StatusDot
                              tone={activity === 'waiting' || noted === 'input' || noted === 'paused' ? 'warn' : activity === 'working' ? 'busy' : live ? 'ok' : 'off'}
                            />
                            <MetaText>
                              {[statusText, runtime?.name ?? conversation.runtimeId, conversation.transport && protocolName(conversation.transport), folderName].filter(Boolean).join(' · ')}
                            </MetaText>
                          </>
                        }
                        trailing={
                          openingId === conversation.id ? (
                            <ActivityIndicator color={colors.muted} size="small" />
                          ) : recoverable ? (
                            <Icon as={RotateCcw} size={15} className="text-warn" />
                          ) : (
                            <Icon as={ChevronRight} size={15} className="text-dim" />
                          )
                        }
                      />
                    </SwipeRow>
                  )
                })}
                {groupTerminals.map((terminal) => {
                  const { title: terminalTitle, state } = terminalSummary(terminal)
                  return (
                    <SwipeRow
                      key={terminal.id}
                      actions={[{ label: t('terminal.close'), color: colors.err, onPress: () => closeTerminal(terminal) }]}
                    >
                      <Row
                        title={terminalTitle || t('terminal.shell')}
                        onPress={() => openTerminal(terminal)}
                        leading={<Icon as={SquareTerminal} size={16} strokeWidth={1.8} className="text-fg-soft" />}
                        meta={
                          <>
                            <StatusDot tone={terminalTone(state)} />
                            <MetaText>
                              {[t(terminalStateLabels[state]), t('terminal.title'), folderOf(terminal.cwd) || t('live.defaultFolder')].join(' · ')}
                            </MetaText>
                          </>
                        }
                        trailing={<Icon as={ChevronRight} size={15} className="text-dim" />}
                      />
                    </SwipeRow>
                  )
                })}
              </View>
            )
          }}
          ListEmptyComponent={
            <View className="flex-1 items-center justify-center p-6">
              <Text className="text-muted text-base text-center">{error || t('live.none')}</Text>
            </View>
          }
        />
      )}

      {createOpen ? (
        <Dialog
          title={kind === 'terminal' ? t('terminal.create') : t('live.newTitle')}
          onClose={() => setCreateOpen(false)}
          header={supportsTerminal ? (
            <View className="h-10 border-b border-b-line mb-3">
              <NavTabs<CreateKind>
                value={kind}
                onChange={switchKind}
                disabled={creating}
                items={[
                  { key: 'conversation', label: t('live.kindConversation'), icon: Plus },
                  { key: 'terminal', label: t('terminal.title'), icon: SquareTerminal },
                ]}
              />
            </View>
          ) : undefined}
          footer={
            <>
              <Button variant="ghost" onPress={() => setCreateOpen(false)}><Text>{t('common.cancel')}</Text></Button>
              {kind === 'terminal' ? (
                <Button
                  online
                  variant="primary"
                  loading={creating}
                  disabled={!selectedMachine || (!!terminalCLI && !program)}
                  onPress={() => void createTerminal()}
                >
                  <Text>{creating ? t('live.starting') : program ? t('terminal.launch', { name: program.name }) : t('live.start')}</Text>
                </Button>
              ) : (
                <Button
                  online
                  variant="primary"
                  loading={creating}
                  disabled={!selectedRuntime || (isolated && !cwd.trim())}
                  onPress={() => void create()}
                >
                  <Text>{creating ? t('live.starting') : t('live.start')}</Text>
                </Button>
              )}
            </>
          }
          nested={
            <>
              {historyOpen ? (
                <Dialog title={t('live.resumeHistory')} flush onClose={() => setHistoryOpen(false)}
                  footer={<Button variant="ghost" onPress={() => setHistoryOpen(false)}><Text>{t('common.cancel')}</Text></Button>}>
                  {historyLoading ? <ActivityIndicator color={colors.muted} /> : null}
                  {historyItems.map((entry) => (
                    <Option key={`${entry.agent}-${entry.id}`} label={entry.title} detail={`${formatDate(entry.updatedAt)} ${formatTime(entry.updatedAt)}`}
                      disabled={Boolean(resumingId)} trailing={resumingId === entry.id ? <ActivityIndicator color={colors.muted} /> : null}
                      onPress={() => void resumeHistory(entry)} />
                  ))}
                  {!historyLoading && historyItems.length === 0 ? <Text className="text-muted text-xs px-4">{t('live.noHistory')}</Text> : null}
                </Dialog>
              ) : null}
              {folderOpen ? (
                <Dialog title={t('live.chooseFolder')} flush onClose={() => setFolderOpen(false)}
                  header={
                    // Where the list is, with the way up beside it, as a file dialog shows it.
                    <View className={cn(field, 'mb-2 flex-row items-center gap-2 bg-panel2 pl-0')}>
                      <Pressable
                        accessibilityRole="button"
                        accessibilityLabel={t('live.parentFolder')}
                        disabled={!folder?.parent || folderLoading}
                        hitSlop={6}
                        className={cn(
                          'self-stretch justify-center px-2.5 border-r border-r-line2',
                          (!folder?.parent || folderLoading) && 'opacity-50',
                        )}
                        onPress={() => folder?.parent && void openFolder(folder.parent)}
                      >
                        <Icon as={CornerLeftUp} size={15} strokeWidth={1.8} className="text-fg-soft" />
                      </Pressable>
                      <Text className="flex-1 text-fg text-sm" numberOfLines={1} ellipsizeMode="head">
                        {folder?.path || t('live.selectFolder')}
                      </Text>
                      {folderLoading ? <ActivityIndicator size="small" color={colors.muted} /> : null}
                    </View>
                  }
                  footer={
                    <>
                      <Button variant="ghost" onPress={() => setFolderOpen(false)}><Text>{t('common.cancel')}</Text></Button>
                      <Button
                        variant="primary"
                        disabled={!folder?.path}
                        onPress={() => {
                          if (!folder?.path) return
                          setCwd(folder.path)
                          setFolderOpen(false)
                        }}
                      >
                        <Text>{t('live.useFolder')}</Text>
                      </Button>
                    </>
                  }>
                  {(folder?.path ? folder.entries : folder?.roots ?? []).map((entry) => (
                    <Pressable
                      key={entry.path}
                      accessibilityRole="button"
                      accessibilityHint={t('live.useFolder')}
                      className="flex-row items-center px-4 gap-2.5 min-h-11 border-b-hairline border-b-line active:bg-panel2"
                      onPress={() => void openFolder(entry.path)}
                      // A long press takes the folder without opening it.
                      onLongPress={() => {
                        setCwd(entry.path)
                        setFolderOpen(false)
                      }}
                    >
                      <Icon as={Folder} size={15} strokeWidth={1.8} className="text-muted" />
                      <Text className="shrink text-fg text-base" numberOfLines={1}>{entry.name}</Text>
                      {!folder?.path && entry.path !== entry.name ? (
                        <Text className="flex-1 text-muted text-xs text-right" numberOfLines={1} ellipsizeMode="head">{entry.path}</Text>
                      ) : null}
                      <View className="ml-auto"><Icon as={ChevronRight} size={14} className="text-dim" /></View>
                    </Pressable>
                  ))}
                  {!folderLoading && folder?.path && folder.entries.length === 0 ? (
                    <Text className="py-4 text-muted text-sm text-center">{t('live.noSubfolders')}</Text>
                  ) : null}
                </Dialog>
              ) : null}
            </>
          }
        >
          <View className="gap-2">
            <Text className="mt-1 text-muted text-sm">{t('live.hostLabel')}</Text>
            {machines.length === 0 ? (
              <Text className="text-muted text-xs">{t('live.noHost')}</Text>
            ) : (
              <MachineSelect machines={machines} value={machineId} label={t('live.hostLabel')}
                onChange={(value) => selectMachine(machines.find((machine) => machine.id === value))} />
            )}
            {kind === 'conversation' ? (
              <>
                <Text className="mt-1 text-muted text-sm">{t('live.runtimeLabel')}</Text>
                <RuntimeSelect
                  runtimes={runtimeOptions.map((runtime) => ({
                    id: runtime.id, name: runtime.name, registryId: runtime.registryId, hint: runtime.version,
                  }))}
                  value={runtimeId}
                  label={t('live.runtimeLabel')}
                  onChange={(value) => {
                    setTransport('auto')
                    setRuntimeId(value)
                  }}
                />
                {protocols.length > 0 && (
                  <>
                    <Text className="mt-1 text-muted text-sm">{t('live.protocol')}</Text>
                    <Segmented
                      label={t('live.protocol')}
                      value={selectedMode}
                      onChange={setTransport}
                      options={(['auto', ...protocols] as const).map((mode) => ({
                        value: mode,
                        label: mode === 'auto' ? `${t('live.auto')} · ${protocolName(protocols[0])}` : protocolName(mode),
                      }))}
                    />
                    {resolved === 'acp' && (
                      <Text className="mt-0.5 text-muted text-xs">{t(selectedRuntime?.loadSession == null
                        ? 'live.resumeUnknown' : selectedRuntime.loadSession ? 'live.resumable' : 'live.notResumable')}</Text>
                    )}
                  </>
                )}
                <TextField value={title} onChangeText={setTitle} placeholder={t('live.hostName')} />
              </>
            ) : programs.length > 0 || terminalCLI ? (
              <>
                <Text className="mt-1 text-muted text-sm">{t('live.terminalProgram')}</Text>
                <Picker
                  value={terminalCLI}
                  label={t('live.terminalProgram')}
                  options={[
                    { value: '', label: t('terminal.shell'), icon: <Icon as={SquareTerminal} size={15} strokeWidth={1.8} className="text-fg" /> },
                    ...programs.map(({ id, name, shell }) => ({
                      value: id, label: name, hint: shell,
                      icon: <RuntimeIcon registryId={runtimeRegistry.get(id)} name={name || id} size={15} />,
                    })),
                  ]}
                  onChange={setTerminalCLI}
                />
              </>
            ) : null}
            <Pressable className={cn(field, 'flex-row items-center gap-2', !selectedMachine && 'opacity-50')} disabled={!selectedMachine}
              onPress={() => void openFolder(cwd)}>
              <Icon as={Folder} size={14} strokeWidth={1.8} className="text-muted" />
              <Text className={cn('shrink text-fg text-base', !cwd && 'text-muted')} numberOfLines={1}>
                {cwd || t('live.chooseFolder')}
              </Text>
            </Pressable>
            {kind === 'conversation' && (
              <>
                <Checkbox checked={isolated} onChange={setIsolated} disabled={creating} label={t('live.worktree')} detail={t('live.worktreeHint')} />
                {canImport && !isolated && (
                  <Pressable
                    className={cn(field, 'flex-row items-center gap-2.5 py-2', !cwd.trim() && 'opacity-50')}
                    disabled={!cwd.trim()}
                    onPress={() => setHistoryOpen(true)}
                  >
                    <Icon as={RotateCcw} size={14} strokeWidth={1.8} className="text-muted" />
                    <View className="flex-1">
                      <Text className="text-fg text-base">{t('live.resumeHistory')}</Text>
                      <Text className="mt-0.5 text-muted text-xs" numberOfLines={1}>
                        {cwd ? t('live.resumeHistoryHint') : t('live.selectFolderFirst')}
                      </Text>
                    </View>
                  </Pressable>
                )}
              </>
            )}
          </View>
        </Dialog>
      ) : null}
    </Screen>
  )
}

const styles = StyleSheet.create({ list: { paddingBottom: 120 } })
