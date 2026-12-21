import { useContext, useEffect, useMemo, useRef, useState } from 'react'
import { ActivityIndicator, Alert, FlatList, Pressable, RefreshControl, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native'
import { Modal } from '../components/Modal'
import { Screen } from '../components/Screen'
import { useTheme, type ThemeColors } from '../lib/theme'
import { TandemeshClient, type Conversation, type DirectTransport, type DirectoryListing, type HistoryEntry, type LiveHost, type Machine, type RuntimeCatalogEntry, type TerminalSession, type WorkState } from '../lib/api'
import { directRuntimes, directSelection, matchingHistory } from '../lib/direct'
import { ChevronRight, CornerLeftUp, Folder, Square, SquareCheck, SquareTerminal, Plus, RotateCcw } from 'lucide-react-native'
import { SwipeRow } from '../components/SwipeRow'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useI18n } from '../lib/i18n'
import { userFacingError } from '../lib/errors'
import { useRouter } from '../lib/RouterContext'
import { Button } from '../components/Button'
import { IconButton, TopBar } from '../components/TopBar'
import { MetaText, Row, SectionHeader } from '../components/Row'
import { MachineSelect, OsIcon, registryIds, RuntimeIcon, RuntimeSelect, StatusDot } from '../components/HostIcons'
import { Picker } from '../components/Picker'
import { terminalStateLabels, terminalTone } from '../components/TerminalRow'
import { TerminalSupport } from '../lib/TerminalSupport'
import { canOpenTerminal, terminalEnded } from '../lib/terminal'
import { terminalCLIs, terminalSummary } from '../lib/terminalList'
import { DIALOG_WIDTH } from '../lib/layout'
import { closeUnlessTyping } from '../lib/modalBack'

type CreateKind = 'conversation' | 'terminal'

// Work states a row names; working and waiting come with the conversation itself.
const NOTED = ['input', 'paused', 'completed', 'failed'] as const

/**
 * Direct: live conversations with an agent on one of your machines, across
 * every workspace, since a machine is not one workspace's; and the current
 * workspace's terminals on the same machines, as the desktop lists them.
 */
export function DirectScreen() {
  const supportsTerminal = useContext(TerminalSupport)
  const { host, token } = useSession()
  // New conversations go to the current workspace; the list shows every workspace's.
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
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
        supportsTerminal ? client.terminals(workspace.id).catch(() => ({ items: [] as TerminalSession[] })) : { items: [] },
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
  }, [client, workspace.id])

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
        const result = await client.history(machineId)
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
    try {
      const conversation = await startConversation({ runtimeId: entry.agent, cwd: entry.cwd, title: entry.title, backendSessionId: entry.id })
      setHistoryOpen(false)
      setCreateOpen(false)
      setOpeningId(conversation.id)
      router.navigate('Conversation', { id: conversation.id })
      setTimeout(() => setOpeningId(''), 600)
      await load()
    } catch (nextError) {
      setError(userFacingError(nextError, t))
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
          <IconButton label={t('live.newTitle')} onPress={() => openCreate('conversation')}>
            <Plus size={21} color={colors.fgSoft} strokeWidth={1.8} />
          </IconButton>
        }
      >
        <View style={styles.titleWrap}>
          <Text style={styles.title}>{t('tabs.direct')}</Text>
        </View>
      </TopBar>

      {loading ? (
        <View style={styles.center}>
          <ActivityIndicator color={colors.muted} />
        </View>
      ) : (
        <FlatList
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
                  <Text style={styles.groupTitle} numberOfLines={1}>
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
                            <RotateCcw color={colors.warn} size={15} />
                          ) : (
                            <ChevronRight color={colors.faint} size={15} />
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
                        leading={<SquareTerminal size={16} color={colors.fgSoft} strokeWidth={1.8} />}
                        meta={
                          <>
                            <StatusDot tone={terminalTone(state)} />
                            <MetaText>
                              {[t(terminalStateLabels[state]), t('terminal.title'), folderOf(terminal.cwd) || t('live.defaultFolder')].join(' · ')}
                            </MetaText>
                          </>
                        }
                        trailing={<ChevronRight color={colors.faint} size={15} />}
                      />
                    </SwipeRow>
                  )
                })}
              </View>
            )
          }}
          ListEmptyComponent={
            <View style={styles.center}>
              <Text style={styles.empty}>{error || t('live.none')}</Text>
            </View>
          }
        />
      )}

      <Modal visible={createOpen} transparent animationType="fade" onRequestClose={closeUnlessTyping(() => setCreateOpen(false))}>
        <Pressable
          accessible={false}
          style={styles.backdrop}
          onPress={() => setCreateOpen(false)}
          onAccessibilityEscape={() => setCreateOpen(false)}
        >
          {/* Taps inside the dialog must not reach the backdrop and close it. */}
          <Pressable accessible={false} style={styles.dialog} onPress={() => {}}>
            <Text style={styles.dialogTitle}>{kind === 'terminal' ? t('terminal.create') : t('live.newTitle')}</Text>
            {supportsTerminal && (
              <View style={styles.tabs} accessibilityRole="tablist">
                {(['conversation', 'terminal'] as const).map((tab) => (
                  <Pressable
                    key={tab}
                    accessibilityRole="tab"
                    accessibilityState={{ selected: tab === kind }}
                    disabled={creating}
                    style={[styles.tab, tab === kind && styles.tabActive]}
                    onPress={() => switchKind(tab)}
                  >
                    {tab === 'terminal'
                      ? <SquareTerminal size={14} color={tab === kind ? colors.fg : colors.muted} strokeWidth={1.8} />
                      : <Plus size={14} color={tab === kind ? colors.fg : colors.muted} strokeWidth={1.8} />}
                    <Text style={[styles.tabText, tab === kind && styles.tabTextActive]}>
                      {tab === 'terminal' ? t('terminal.title') : t('live.kindConversation')}
                    </Text>
                  </Pressable>
                ))}
              </View>
            )}
            {/* Scrolls when the open lists outgrow a short window, such as a phone on its side. */}
            <ScrollView style={styles.dialogBody} contentContainerStyle={styles.dialogBodyContent} keyboardShouldPersistTaps="handled">
              <Text style={styles.sectionLabel}>{t('live.hostLabel')}</Text>
              {machines.length === 0 ? (
                <Text style={styles.warn}>{t('live.noHost')}</Text>
              ) : (
                <MachineSelect machines={machines} value={machineId} label={t('live.hostLabel')}
                  onChange={(value) => selectMachine(machines.find((machine) => machine.id === value))} />
              )}
              {kind === 'conversation' ? (
                <>
                  <Text style={styles.sectionLabel}>{t('live.runtimeLabel')}</Text>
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
                      <Text style={styles.sectionLabel}>{t('live.protocol')}</Text>
                      <View style={styles.protocols}>
                        {(['auto', ...protocols] as const).map((mode) => (
                          <Button
                            key={mode}
                            size="sm"
                            variant={mode === selectedMode ? 'primary' : 'ghost'}
                            label={mode === 'auto' ? `${t('live.auto')} · ${protocolName(protocols[0])}` : protocolName(mode)}
                            onPress={() => setTransport(mode)}
                          />
                        ))}
                      </View>
                      {resolved === 'acp' && (
                        <Text style={styles.agentMeta}>{t(selectedRuntime?.loadSession == null
                          ? 'live.resumeUnknown' : selectedRuntime.loadSession ? 'live.resumable' : 'live.notResumable')}</Text>
                      )}
                    </>
                  )}
                  <TextInput
                    value={title}
                    onChangeText={setTitle}
                    placeholder={t('live.hostName')}
                    placeholderTextColor={colors.muted}
                    style={styles.input}
                  />
                </>
              ) : programs.length > 0 || terminalCLI ? (
                <>
                  <Text style={styles.sectionLabel}>{t('live.terminalProgram')}</Text>
                  <Picker
                    value={terminalCLI}
                    label={t('live.terminalProgram')}
                    options={[
                      { value: '', label: t('terminal.shell'), icon: <SquareTerminal size={15} color={colors.fg} strokeWidth={1.8} /> },
                      ...programs.map(({ id, name, shell }) => ({
                        value: id, label: name, hint: shell,
                        icon: <RuntimeIcon registryId={runtimeRegistry.get(id)} name={name || id} size={15} />,
                      })),
                    ]}
                    onChange={setTerminalCLI}
                  />
                </>
              ) : null}
              <Pressable style={[styles.folderButton, !selectedMachine && styles.disabled]} disabled={!selectedMachine}
                onPress={() => void openFolder(cwd)}>
                <Folder size={14} color={colors.muted} strokeWidth={1.8} />
                <Text style={[styles.folderPath, !cwd && styles.placeholder]} numberOfLines={1}>
                  {cwd || t('live.chooseFolder')}
                </Text>
              </Pressable>
              {kind === 'conversation' && (
                <>
                  <Pressable
                    accessibilityRole="checkbox"
                    accessibilityState={{ checked: isolated }}
                    disabled={creating}
                    style={styles.checkRow}
                    onPress={() => setIsolated(value => !value)}
                  >
                    {isolated ? <SquareCheck color={colors.accent} size={16} /> : <Square color={colors.muted} size={16} />}
                    <View style={styles.fill}>
                      <Text style={styles.agentName}>{t('live.worktree')}</Text>
                      <Text style={styles.agentMeta}>{t('live.worktreeHint')}</Text>
                    </View>
                  </Pressable>
                  {canImport && !isolated && (
                    <Pressable
                      style={[styles.historyButton, !cwd.trim() && styles.disabled]}
                      disabled={!cwd.trim()}
                      onPress={() => setHistoryOpen(true)}
                    >
                      <RotateCcw size={14} color={colors.muted} strokeWidth={1.8} />
                      <View style={styles.fill}>
                        <Text style={styles.agentName}>{t('live.resumeHistory')}</Text>
                        <Text style={styles.agentMeta} numberOfLines={1}>
                          {cwd ? t('live.resumeHistoryHint') : t('live.selectFolderFirst')}
                        </Text>
                      </View>
                    </Pressable>
                  )}
                </>
              )}
            </ScrollView>
            <View style={styles.dialogActions}>
              <Button label={t('common.cancel')} variant="ghost" onPress={() => setCreateOpen(false)} />
              {kind === 'terminal' ? (
                <Button
                  label={creating ? t('live.starting') : program ? t('terminal.launch', { name: program.name }) : t('live.start')}
                  variant="primary"
                  loading={creating}
                  disabled={!selectedMachine || (!!terminalCLI && !program)}
                  onPress={() => void createTerminal()}
                />
              ) : (
                <Button
                  label={creating ? t('live.starting') : t('live.start')}
                  variant="primary"
                  loading={creating}
                  disabled={!selectedRuntime || (isolated && !cwd.trim())}
                  onPress={() => void create()}
                />
              )}
            </View>
          </Pressable>
        </Pressable>

        {/* iOS presents one modal per screen; these pickers open over the dialog, so they live inside it. */}
        <Modal visible={historyOpen} transparent animationType="fade" onRequestClose={() => setHistoryOpen(false)}>
          <Pressable
            accessible={false}
            style={styles.backdrop}
            onPress={() => setHistoryOpen(false)}
            onAccessibilityEscape={() => setHistoryOpen(false)}
          >
            <View style={styles.dialog}>
              <Text style={styles.dialogTitle}>{t('live.resumeHistory')}</Text>
              <ScrollView style={styles.historyList}>
                {historyLoading ? <ActivityIndicator color={colors.muted} /> : null}
                {historyItems.map((entry) => (
                  <Pressable key={`${entry.agent}-${entry.id}`} style={styles.historyRow} onPress={() => void resumeHistory(entry)}>
                    <Text style={styles.agentName} numberOfLines={1}>{entry.title}</Text>
                    <Text style={styles.agentMeta} numberOfLines={1}>{entry.agent} · {entry.cwd}</Text>
                  </Pressable>
                ))}
                {!historyLoading && historyItems.length === 0 ? <Text style={styles.warn}>{t('live.noHistory')}</Text> : null}
              </ScrollView>
              <View style={styles.dialogActions}>
                <Button label={t('common.cancel')} variant="ghost" onPress={() => setHistoryOpen(false)} />
              </View>
            </View>
          </Pressable>
        </Modal>

        <Modal visible={folderOpen} transparent animationType="fade" onRequestClose={() => setFolderOpen(false)}>
          <Pressable
            accessible={false}
            style={styles.backdrop}
            onPress={() => setFolderOpen(false)}
            onAccessibilityEscape={() => setFolderOpen(false)}
          >
            <Pressable accessible={false} style={styles.dialog} onPress={() => {}}>
              <Text style={styles.dialogTitle}>{t('live.chooseFolder')}</Text>
              {/* Where the list is, with the way up beside it, as a file dialog shows it. */}
              <View style={styles.pathBar}>
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel={t('live.parentFolder')}
                  disabled={!folder?.parent || folderLoading}
                  hitSlop={6}
                  style={[styles.pathUp, (!folder?.parent || folderLoading) && styles.disabled]}
                  onPress={() => folder?.parent && void openFolder(folder.parent)}
                >
                  <CornerLeftUp size={15} color={colors.fgSoft} strokeWidth={1.8} />
                </Pressable>
                <Text style={styles.pathText} numberOfLines={1} ellipsizeMode="head">
                  {folder?.path || t('live.selectFolder')}
                </Text>
                {folderLoading ? <ActivityIndicator size="small" color={colors.muted} /> : null}
              </View>
              <ScrollView style={styles.folderList} contentContainerStyle={styles.folderListContent} keyboardShouldPersistTaps="handled">
                {(folder?.path ? folder.entries : folder?.roots ?? []).map((entry) => (
                  <Pressable
                    key={entry.path}
                    accessibilityRole="button"
                    accessibilityHint={t('live.useFolder')}
                    style={({ pressed }) => [styles.folderRow, pressed && styles.folderRowPressed]}
                    onPress={() => void openFolder(entry.path)}
                    // A long press takes the folder without opening it.
                    onLongPress={() => {
                      setCwd(entry.path)
                      setFolderOpen(false)
                    }}
                  >
                    <Folder size={15} color={colors.muted} strokeWidth={1.8} />
                    <Text style={styles.folderName} numberOfLines={1}>{entry.name}</Text>
                    {!folder?.path && entry.path !== entry.name ? (
                      <Text style={styles.folderHint} numberOfLines={1} ellipsizeMode="head">{entry.path}</Text>
                    ) : null}
                    <ChevronRight size={14} color={colors.faint} style={styles.folderChevron} />
                  </Pressable>
                ))}
                {!folderLoading && folder?.path && folder.entries.length === 0 ? (
                  <Text style={styles.folderEmpty}>{t('live.noSubfolders')}</Text>
                ) : null}
              </ScrollView>
              <View style={styles.dialogActions}>
                <Button label={t('common.cancel')} variant="ghost" onPress={() => setFolderOpen(false)} />
                <Button
                  label={t('live.useFolder')}
                  variant="primary"
                  disabled={!folder?.path}
                  onPress={() => {
                    if (!folder?.path) return
                    setCwd(folder.path)
                    setFolderOpen(false)
                  }}
                />
              </View>
            </Pressable>
          </Pressable>
        </Modal>
      </Modal>
    </Screen>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    protocols: { flexDirection: 'row', flexWrap: 'wrap', gap: 4 },
    fill: { flex: 1 },
    titleWrap: { flex: 1, justifyContent: 'center' },
    title: { color: c.fg, fontSize: 17, fontWeight: '700' },
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24 },
    empty: { color: c.muted, fontSize: 13, textAlign: 'center' },
    list: { paddingBottom: 120 },
    groupTitle: { flexShrink: 1, color: c.muted, fontSize: 11, fontWeight: '600', letterSpacing: 0.6, textTransform: 'uppercase' },
    backdrop: { flex: 1, backgroundColor: 'rgba(0,0,0,0.55)', justifyContent: 'center', padding: 24 },
    dialogBody: { flexShrink: 1 },
    dialogBodyContent: { gap: 8 },
    dialog: { ...DIALOG_WIDTH, maxHeight: '100%', borderRadius: 12, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 18, gap: 8 },
    dialogTitle: { color: c.fg, fontSize: 16, fontWeight: '600', marginBottom: 4 },
    historyButton: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 10,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel,
      paddingHorizontal: 10,
      paddingVertical: 8,
    },
    historyList: { maxHeight: 380 },
    historyRow: { borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: c.line, paddingVertical: 9 },
    sectionLabel: { color: c.muted, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1, marginTop: 4 },
    // As the desktop's tabs: the chosen one underlined in the text colour.
    tabs: { flexDirection: 'row', gap: 4, borderBottomWidth: 1, borderBottomColor: c.line, marginBottom: 4 },
    tab: { flexDirection: 'row', alignItems: 'center', gap: 6, marginBottom: -1, borderBottomWidth: 2, borderBottomColor: 'transparent', paddingHorizontal: 12, paddingVertical: 8 },
    tabActive: { borderBottomColor: c.fg },
    tabText: { color: c.muted, fontSize: 13 },
    tabTextActive: { color: c.fg, fontWeight: '500' },
    agentName: { color: c.fg, fontSize: 13 },
    agentMeta: { color: c.muted, fontSize: 10.5, marginTop: 2 },
    warn: { color: c.muted, fontSize: 11 },
    input: {
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel,
      color: c.fg,
      minHeight: 40,
      paddingHorizontal: 10,
      paddingVertical: 9,
      fontSize: 13,
      marginTop: 4,
    },
    dialogActions: { flexDirection: 'row', justifyContent: 'flex-end', gap: 10, marginTop: 8 },
    disabled: { opacity: 0.5 },
    folderButton: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      minHeight: 40,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel,
      paddingHorizontal: 10,
      marginTop: 4,
    },
    folderPath: { flexShrink: 1, color: c.fg, fontSize: 12 },
    placeholder: { color: c.muted },
    checkRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 8, paddingVertical: 6 },
    pathBar: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      minHeight: 36,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      paddingRight: 10,
    },
    pathUp: { alignSelf: 'stretch', justifyContent: 'center', paddingHorizontal: 10, borderRightWidth: 1, borderRightColor: c.line2 },
    pathText: { flex: 1, color: c.fg, fontSize: 12 },
    // Flat rows divided by hairlines, as the desktop's folder list; the list scrolls, the dialog does not grow.
    folderList: { flexShrink: 1, maxHeight: 420, borderRadius: 6, borderWidth: 1, borderColor: c.line },
    folderListContent: { paddingVertical: 2 },
    folderRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 10,
      minHeight: 40,
      paddingHorizontal: 10,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: c.line,
    },
    folderRowPressed: { backgroundColor: c.panel2 },
    folderChevron: { marginLeft: 'auto' },
    folderName: { flexShrink: 1, color: c.fg, fontSize: 13 },
    folderHint: { flex: 1, color: c.muted, fontSize: 11, textAlign: 'right' },
    folderEmpty: { color: c.muted, fontSize: 12, textAlign: 'center', paddingVertical: 16 },
  })
