import { useContext, useEffect, useMemo, useRef, useState } from 'react'
import { ActivityIndicator, Alert, FlatList, Pressable, RefreshControl, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native'
import { Modal } from '../components/Modal'
import { Screen } from '../components/Screen'
import { useTheme, type ThemeColors } from '../lib/theme'
import { TandemeshClient, type Conversation, type DirectTransport, type DirectoryListing, type HistoryEntry, type LiveHost, type Machine } from '../lib/api'
import { directRuntimes, directSelection, matchingHistory } from '../lib/direct'
import { Check, ChevronDown, ChevronRight, Square, SquareCheck, SquareTerminal, Plus, RotateCcw } from 'lucide-react-native'
import { SwipeRow } from '../components/SwipeRow'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useI18n } from '../lib/i18n'
import { userFacingError } from '../lib/errors'
import { useRouter } from '../lib/RouterContext'
import { Button } from '../components/Button'
import { useStatusLabel } from '../components/Status'
import { IconButton, TopBar } from '../components/TopBar'
import { MetaText, Row, SectionHeader } from '../components/Row'
import { OsIcon, RuntimeIcon, StatusDot } from '../components/HostIcons'
import { TerminalSupport } from '../lib/TerminalSupport'
import { DIALOG_WIDTH } from '../lib/layout'
import { closeUnlessTyping } from '../lib/modalBack'

/**
 * Direct: live conversations with an agent on one of your machines, across
 * every workspace, since a machine is not one workspace's.
 */
export function DirectScreen() {
  const supportsTerminal = useContext(TerminalSupport)
  const { host, token } = useSession()
  // New conversations go to the current workspace; the list shows every workspace's.
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  const statusLabel = useStatusLabel()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(host, token))
  const [conversations, setConversations] = useState<Conversation[]>([])
  const [hosts, setHosts] = useState<Machine[]>([])
  const [liveHosts, setLiveHosts] = useState<LiveHost[]>([])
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
  const [runtimeOpen, setRuntimeOpen] = useState(false)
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
      const [result, machineResult, liveResult] = await Promise.all([
        client.conversations('all'),
        client.machines(),
        client.liveHosts(),
      ])
      setConversations(result.items)
      setHosts(machineResult.items)
      setLiveHosts(liveResult.items)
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

  const selectMachine = (machine?: Machine) => {
    folderRequest.current++
    setFolderOpen(false)
    setFolderLoading(false)
    setMachineId(machine?.id ?? '')
    setRuntimeId(directRuntimes(machine)[0]?.id ?? '')
    setTransport('auto')
    setRuntimeOpen(false)
    setIsolated(false)
    setCwd('')
    setFolder(null)
    setHistoryItems([])
  }

  const machines = hosts.filter((machine) => machine.status === 'online' && directRuntimes(machine).length > 0)
  const openCreate = () => {
    selectMachine(machines[0])
    setCreateOpen(true)
  }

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

  const groups = useMemo(() => {
    const map = new Map<string, Conversation[]>()
    for (const conversation of conversations) {
      const key = conversation.machineId || '-'
      map.set(key, [...(map.get(key) ?? []), conversation])
    }
    return [...map.entries()]
  }, [conversations])

  return (
    <Screen>
      <TopBar
        actions={
          <>
            {supportsTerminal && (
              <IconButton label={t('terminal.title')} onPress={() => router.navigate('Terminal')}>
                <SquareTerminal size={20} color={colors.fgSoft} strokeWidth={1.8} />
              </IconButton>
            )}
            <IconButton label={t('live.start')} onPress={openCreate}>
              <Plus size={21} color={colors.fgSoft} strokeWidth={1.8} />
            </IconButton>
          </>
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
          renderItem={({ item: [groupMachineId, items] }) => {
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
                  const statusText =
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
                  const folderName = conversation.cwd?.split(/[\\/]/).filter(Boolean).pop()
                  return (
                    <SwipeRow
                      key={conversation.id}
                      actions={[
                        ...(supportsTerminal && conversation.machineId ? [{
                          label: t('terminal.title'),
                          color: colors.info,
                          onPress: () => router.navigate('Terminal', {
                            machineId: conversation.machineId, cwd: conversation.cwd ?? '', workspaceId: conversation.workspaceId,
                          }),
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
                              tone={activity === 'waiting' ? 'warn' : activity === 'working' ? 'busy' : live ? 'ok' : 'off'}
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

      <Modal visible={createOpen} transparent animationType="fade" onRequestClose={closeUnlessTyping(() => { setCreateOpen(false); setRuntimeOpen(false) })}>
        <Pressable
          accessible={false}
          style={styles.backdrop}
          onPress={() => setCreateOpen(false)}
          onAccessibilityEscape={() => setCreateOpen(false)}
        >
          <View style={styles.dialog}>
            <Text style={styles.dialogTitle}>{t('live.newTitle')}</Text>
            {/* Scrolls when hosts and runtimes outgrow a short window, such as a phone on its side. */}
            <ScrollView style={styles.dialogBody} contentContainerStyle={styles.dialogBodyContent} keyboardShouldPersistTaps="handled">
              <Text style={styles.sectionLabel}>{t('live.hostLabel')}</Text>
              {!machines.length && <Text style={styles.warn}>{t('live.noHost')}</Text>}
              {machines.map((machine) => (
                <Pressable
                  key={machine.id}
                  style={[styles.agentRow, machine.id === machineId && styles.agentActive]}
                  accessibilityRole="radio"
                  accessibilityState={{ checked: machine.id === machineId, selected: machine.id === machineId }}
                  onPress={() => selectMachine(machine)}
                >
                  <Text style={styles.agentName}>{machine.name}</Text>
                  <Text style={styles.agentMeta}>{statusLabel(machine.status)}</Text>
                </Pressable>
              ))}
              <Text style={styles.sectionLabel}>{t('live.runtimeLabel')}</Text>
              <Pressable style={styles.dropdown} onPress={() => setRuntimeOpen((open) => !open)}>
                <View style={styles.fill}>
                  <Text style={styles.agentName}>{selectedRuntime?.name ?? t('live.selectRuntime')}</Text>
                  <Text style={styles.agentMeta}>
                    {selectedRuntime ? selectedRuntime.version || selectedRuntime.id : t('live.selectRuntime')}
                  </Text>
                </View>
                <ChevronDown color={colors.muted} size={17} />
              </Pressable>
              {runtimeOpen && (
                <View style={styles.dropdownMenu}>
                  {runtimeOptions.map((runtime) => (
                    <Pressable
                      key={runtime.id}
                      style={[styles.dropdownItem, runtime.id === runtimeId && styles.dropdownItemActive]}
                      accessibilityRole="radio"
                      accessibilityState={{ checked: runtime.id === runtimeId, selected: runtime.id === runtimeId }}
                      onPress={() => {
                        setTransport('auto')
                        setRuntimeId(runtime.id)
                        setRuntimeOpen(false)
                      }}
                    >
                      <View style={styles.fill}>
                        <Text style={styles.agentName}>{runtime.name}</Text>
                        <Text style={styles.agentMeta}>{runtime.version || runtime.id}</Text>
                      </View>
                      {runtime.id === runtimeId ? <Check color={colors.accent} size={16} /> : null}
                    </Pressable>
                  ))}
                  {runtimeOptions.length === 0 ? (
                    <Text style={styles.warn}>{t('live.noRuntimes')}</Text>
                  ) : null}
                </View>
              )}
              {protocols.length > 0 && (
                <>
                  <Text style={styles.sectionLabel}>{t('live.protocol')}</Text>
                  <View style={styles.protocols}>
                    {(['auto', ...protocols] as const).map((mode) => (
                      <Pressable key={mode} style={[styles.agentRow, mode === selectedMode && styles.agentActive]}
                        accessibilityRole="radio" accessibilityState={{ checked: mode === selectedMode, selected: mode === selectedMode }}
                        onPress={() => setTransport(mode)}>
                        <Text style={styles.agentName}>
                          {mode === 'auto' ? `${t('live.auto')} · ${protocolName(protocols[0])}` : protocolName(mode)}
                        </Text>
                      </Pressable>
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
              <Pressable style={styles.folderButton} onPress={() => void openFolder(cwd)}>
                <Text style={styles.folderLabel}>{t('live.chooseFolder')}</Text>
                <Text style={styles.folderPath} numberOfLines={1}>
                  {cwd || t('live.selectFolder')}
                </Text>
              </Pressable>
              <Pressable
                accessibilityRole="checkbox"
                accessibilityState={{ checked: isolated }}
                disabled={creating}
                style={styles.folderButton}
                onPress={() => setIsolated(value => !value)}
              >
                <View style={styles.checkRow}>
                  {isolated ? <SquareCheck color={colors.accent} size={16} /> : <Square color={colors.muted} size={16} />}
                  <Text style={[styles.folderPath, { marginTop: 0 }]}>{t('live.worktree')}</Text>
                </View>
                <Text style={styles.folderPath}>{t('live.worktreeHint')}</Text>
              </Pressable>
              {canImport && !isolated && (
                <Pressable
                  style={[styles.historyButton, !cwd.trim() && styles.disabled]}
                  disabled={!cwd.trim()}
                  onPress={() => setHistoryOpen(true)}
                >
                  <Text style={styles.historyButtonText}>{t('live.resumeHistory')}</Text>
                  <Text style={styles.folderPath} numberOfLines={1}>
                    {cwd ? `${t('live.resumeHistoryHint')} · ${cwd}` : t('live.selectFolderFirst')}
                  </Text>
                </Pressable>
              )}
            </ScrollView>
            <View style={styles.dialogActions}>
              <Button label={t('common.cancel')} variant="ghost" onPress={() => setCreateOpen(false)} />
              <Button
                label={creating ? t('live.starting') : t('live.start')}
                variant="primary"
                loading={creating}
                disabled={!selectedRuntime || (isolated && !cwd.trim())}
                onPress={() => void create()}
              />
            </View>
          </View>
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
            <View style={styles.dialog}>
              <Text style={styles.dialogTitle}>{t('live.chooseFolder')}</Text>
              <Text style={styles.folderPath}>{folder?.path || t('live.selectFolder')}</Text>
              {folder?.parent ? (
                <Pressable style={styles.agentRow} onPress={() => void openFolder(folder.parent)}>
                  <Text style={styles.agentName}>.. {t('live.parentFolder')}</Text>
                </Pressable>
              ) : null}
              <ScrollView style={styles.folderList}>
                {folderLoading ? <ActivityIndicator color={colors.muted} /> : null}
                {(folder?.path ? folder.entries : folder?.roots ?? []).map((entry) => (
                  <Pressable
                    key={entry.path}
                    style={styles.agentRow}
                    onPress={() => void openFolder(entry.path)}
                    onLongPress={() => {
                      setCwd(entry.path)
                      setFolderOpen(false)
                    }}
                  >
                    <Text style={styles.agentName}>{entry.name}</Text>
                    <Text style={styles.agentMeta}>{entry.path}</Text>
                  </Pressable>
                ))}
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
            </View>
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
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line,
      backgroundColor: c.panel2,
      paddingHorizontal: 10,
      paddingVertical: 8,
    },
    historyButtonText: { color: c.fg, fontSize: 12, textAlign: 'center' },
    historyList: { maxHeight: 380 },
    historyRow: { borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: c.line, paddingVertical: 9 },
    sectionLabel: { color: c.muted, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1, marginTop: 4 },
    agentRow: { borderRadius: 8, borderWidth: 1, borderColor: c.line, padding: 10 },
    agentActive: { borderColor: c.line2, backgroundColor: c.panel2 },
    dropdown: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      paddingHorizontal: 12,
      paddingVertical: 10,
    },
    dropdownMenu: {
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel,
      padding: 4,
      gap: 2,
    },
    dropdownItem: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      borderRadius: 6,
      paddingHorizontal: 9,
      paddingVertical: 8,
    },
    dropdownItemActive: { backgroundColor: c.panel2 },
    agentName: { color: c.fg, fontSize: 13 },
    agentMeta: { color: c.muted, fontSize: 10.5, marginTop: 2 },
    warn: { color: c.muted, fontSize: 11 },
    input: {
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      color: c.fg,
      paddingHorizontal: 12,
      paddingVertical: 10,
      fontSize: 13,
      marginTop: 4,
    },
    dialogActions: { flexDirection: 'row', justifyContent: 'flex-end', gap: 10, marginTop: 8 },
    disabled: { opacity: 0.5 },
    folderButton: {
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      paddingHorizontal: 12,
      paddingVertical: 9,
    },
    folderLabel: { color: c.muted, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1 },
    folderPath: { color: c.fg, fontSize: 12, marginTop: 4 },
    checkRow: { flexDirection: 'row', alignItems: 'center', gap: 6, marginTop: 4 },
    folderList: { maxHeight: 420 },
  })
