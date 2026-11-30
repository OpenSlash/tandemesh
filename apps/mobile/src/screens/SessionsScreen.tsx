import { useEffect, useMemo, useState } from 'react'
import {
  ActivityIndicator,
  Alert,
  FlatList,
  Modal,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
  useWindowDimensions,
} from 'react-native'
import { Screen } from '../components/Screen'
import { useTheme, type ThemeColors } from '../lib/theme'
import { TandemeshClient, type Agent, type Conversation, type DirectoryListing, type HistoryEntry, type LiveHost, type Machine } from '../lib/api'
import { Bot, Check, ChevronDown, ChevronRight, Cpu, RotateCcw, Sparkles, Terminal, Trash2, Unplug, Wifi, WifiOff } from 'lucide-react-native'
import { SwipeRow } from '../components/SwipeRow'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useI18n } from '../lib/i18n'
import { userFacingError } from '../lib/errors'
import { useRouter } from '../lib/RouterContext'

function RuntimeGlyph({ id, color, size = 16 }: { id: string; color: string; size?: number }) {
  switch (id.toLowerCase()) {
    case 'claude':
      return <Sparkles color={color} size={size} />
    case 'codex':
      return <Terminal color={color} size={size} />
    case 'dsh':
    case 'deepseek':
      return <Cpu color={color} size={size} />
    default:
      return <Bot color={color} size={size} />
  }
}

export function SessionsScreen() {
  const { host, token } = useSession()
  const { workspace } = useWorkspace()
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(host, token))
  const [conversations, setConversations] = useState<Conversation[]>([])
  const [machines, setMachines] = useState<Machine[]>([])
  const [hosts, setHosts] = useState<Machine[]>([])
  const [liveHosts, setLiveHosts] = useState<LiveHost[]>([])
  const [agents, setAgents] = useState<Agent[]>([])
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [error, setError] = useState('')
  const [selected, setSelected] = useState<Conversation | null>(null)
  const [createOpen, setCreateOpen] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [historyItems, setHistoryItems] = useState<HistoryEntry[]>([])
  const [historyLoading, setHistoryLoading] = useState(false)
  const [machineId, setMachineId] = useState('')
  const [runtimeId, setRuntimeId] = useState('')
  const [runtimeOpen, setRuntimeOpen] = useState(false)
  const [title, setTitle] = useState('')
  const [cwd, setCwd] = useState('')
  const [folderOpen, setFolderOpen] = useState(false)
  const [folder, setFolder] = useState<DirectoryListing | null>(null)
  const [folderLoading, setFolderLoading] = useState(false)
  const [creating, setCreating] = useState(false)
  const [openingId, setOpeningId] = useState('')
  const { width } = useWindowDimensions()
  const columns = width >= 700 ? 2 : 1

  const load = async () => {
    try {
      const [result, machineResult, liveResult] = await Promise.all([
        client.conversations(workspace.id),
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
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [client, workspace.id])

  const openCreate = async () => {
    setCreateOpen(true)
    try {
      const [machineResult, agentResult] = await Promise.all([client.machines(), client.agents(workspace.id)])
      setHosts(machineResult.items)
      const available = machineResult.items.filter(
        (machine) => machine.status !== 'offline' && (machine.runtimeDetails ?? []).some((runtime) => runtime.status === 'ready'),
      )
      setMachines(available)
      setAgents(agentResult.items)
      const firstMachine = available[0]
      setMachineId(firstMachine?.id ?? '')
      const readyRuntimes = (firstMachine?.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
      const preferred = readyRuntimes.find((runtime) =>
        agentResult.items.some((agent) => agent.backend === runtime.id && (!agent.machineId || agent.machineId === firstMachine?.id)),
      )
      setRuntimeId((preferred ?? readyRuntimes[0])?.id ?? '')
    } catch {
      setMachines([])
      setAgents([])
    }
  }

  const selectedMachine = machines.find((machine) => machine.id === machineId)
  const runtimeOptions = (selectedMachine?.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
  const selectedAgent = agents.find((agent) => agent.backend === runtimeId && (!agent.machineId || agent.machineId === machineId))
  const selectedRuntime = selectedMachine?.runtimeDetails?.find((runtime) => runtime.id === runtimeId)

  useEffect(() => {
    if (!createOpen || machines.length === 0) return
    const ready = (machine?: Machine) =>
      Boolean(machine?.runtimeDetails?.some((runtime) => runtime.status === 'ready'))
    const current = machines.find((machine) => machine.id === machineId)
    if (!current || !ready(current)) {
      const first = machines.find((machine) => ready(machine)) ?? machines[0]
      setMachineId(first.id)
      const readyRuntimes = (first.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
      const preferred = readyRuntimes.find((runtime) =>
        agents.some((agent) => agent.backend === runtime.id && (!agent.machineId || agent.machineId === first.id)),
      )
      setRuntimeId((preferred ?? readyRuntimes[0])?.id ?? '')
      return
    }
    if (
      !current.runtimeDetails?.some(
        (runtime) =>
          runtime.id === runtimeId &&
          runtime.status === 'ready' &&
          agents.some((agent) => agent.backend === runtime.id && (!agent.machineId || agent.machineId === current.id)),
      )
    ) {
      const readyRuntimes = (current.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
      const preferred = readyRuntimes.find((runtime) =>
        agents.some((agent) => agent.backend === runtime.id && (!agent.machineId || agent.machineId === current.id)),
      )
      setRuntimeId((preferred ?? readyRuntimes[0])?.id ?? '')
    }
  }, [createOpen, machines, agents, machineId, runtimeId])

  const create = async () => {
    if (!selectedAgent || !machineId || !runtimeId) return
    setCreating(true)
    try {
      const conversation = await client.createConversation(selectedAgent.id, {
        workspaceId: workspace.id,
        machineId,
        runtimeId,
        provider: runtimeId,
        cwd,
        title: title.trim() || `${selectedRuntime?.name ?? runtimeId} chat`,
      })
      setCreateOpen(false)
      setTitle('')
      setSelected(conversation)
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
    setFolderOpen(true)
    setFolderLoading(true)
    try {
      setFolder(await client.directories(path))
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setFolderLoading(false)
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
            if (selected?.id === conversation.id) setSelected(null)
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

  const openHistory = async () => {
    const normalized = cwd.replace(/\\/g, '/').replace(/\/$/, '').toLowerCase()
    if (!normalized) {
      setError(t('live.selectFolderFirst'))
      return
    }
    setHistoryOpen(true)
    setHistoryLoading(true)
    try {
      const result = await client.history('')
      setHistoryItems(
        result.items.filter(
          (entry) => entry.cwd.replace(/\\/g, '/').replace(/\/$/, '').toLowerCase() === normalized,
        ),
      )
    } catch {
      setHistoryItems([])
    } finally {
      setHistoryLoading(false)
    }
  }

  const resumeHistory = async (entry: HistoryEntry) => {
    const agent = agents.find(
      (item) => item.backend === entry.agent && (!item.machineId || item.machineId === machineId),
    )
    if (!agent) {
      setError(t('live.noRuntimeAgent'))
      return
    }
    try {
      const conversation = await client.createConversation(agent.id, {
        workspaceId: workspace.id,
        machineId: agent.machineId || machineId,
        runtimeId: entry.agent,
        provider: entry.agent,
        title: entry.title,
        cwd: entry.cwd,
        backendSessionId: entry.id,
      })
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
      const key = `${conversation.machineId || '-'}::${conversation.runtimeId || '-'}`
      map.set(key, [...(map.get(key) ?? []), conversation])
    }
    return [...map.entries()]
  }, [conversations])

  return (
    <Screen>
      <View style={styles.header}>
        <View style={styles.headerText}>
          <Text style={styles.brand}>Tandemesh</Text>
          <Text style={styles.title}>{t('live.conversationsTitle')}</Text>
        </View>
        <Pressable style={styles.newButton} onPress={() => void openCreate()}>
          <Text style={styles.newButtonText}>{t('live.start')}</Text>
        </Pressable>
      </View>

      {loading ? (
        <View style={styles.center}>
          <ActivityIndicator color={colors.textMuted} />
        </View>
      ) : (
        <FlatList
          data={groups}
          keyExtractor={([key]) => key}
          contentContainerStyle={styles.list}
          refreshControl={
            <RefreshControl
              refreshing={refreshing}
              tintColor={colors.textMuted}
              onRefresh={() => {
                setRefreshing(true)
                void load()
              }}
            />
          }
          renderItem={({ item: [key, items] }) => {
            const [groupMachineId, groupRuntimeId] = key.split('::')
            const machine = hosts.find((entry) => entry.id === groupMachineId)
            const runtime = machine?.runtimeDetails?.find((entry) => entry.id === groupRuntimeId)
            const hostOnline = machine?.status === 'online'
            return (
              <View style={styles.group}>
                <View style={styles.groupHeader}>
                  {hostOnline ? <Wifi color="#22c55e" size={12} /> : <WifiOff color={colors.textMuted} size={12} />}
                  <Text style={styles.groupTitle}>
                    {machine?.name ?? (groupMachineId === '-' ? 'Host' : groupMachineId)}
                    {runtime?.name ? ` · ${runtime.name}` : groupRuntimeId !== '-' ? ` · ${groupRuntimeId}` : ''}
                  </Text>
                  {hostOnline ? <Text style={styles.onlineText}>online</Text> : null}
                </View>
                <View style={styles.rows}>
                  {items.map((conversation) => {
                    const agent = agents.find((entry) => entry.id === conversation.agentId)
                    const online = liveHosts.some((entry) => entry.id === conversation.hostId)
                    const recoverable = conversation.status === 'disconnected' && Boolean(conversation.backendSessionId)
                    const statusText =
                      conversation.status === 'closed'
                        ? t('live.statusClosed')
                        : online && conversation.status === 'active'
                          ? t('live.statusOnline')
                          : recoverable
                            ? t('live.statusRecoverable')
                            : t('live.statusOffline')
                    return (
                      <SwipeRow
                        key={conversation.id}
                        actions={[
                          ...(recoverable
                            ? [
                                {
                                  label: t('live.resume'),
                                  color: '#2563eb',
                                  onPress: () => void openConversation(conversation),
                                },
                              ]
                            : [
                                {
                                  label: t('live.disconnect'),
                                  color: '#d97706',
                                  onPress: () => disconnect(conversation),
                                },
                              ]),
                          {
                            label: t('common.delete'),
                            color: colors.danger,
                            onPress: () => remove(conversation),
                          },
                        ]}
                      >
                        <Pressable style={styles.row} onPress={() => void openConversation(conversation)}>
                          <View style={styles.runtimeIcon}>
                            <RuntimeGlyph id={conversation.runtimeId} color={colors.text} size={17} />
                          </View>
                          <View style={styles.rowBody}>
                            <Text style={styles.rowTitle} numberOfLines={1}>
                              {conversation.title}
                            </Text>
                            <Text style={styles.rowMeta} numberOfLines={1}>
                              {agent?.name ?? conversation.agentId} · {conversation.runtimeId} ·{' '}
                              {conversation.cwd?.split(/[\\/]/).filter(Boolean).pop() ?? ''}
                            </Text>
                          </View>
                          <View style={styles.rowStatus}>
                            {openingId === conversation.id ? (
                              <ActivityIndicator color={colors.textMuted} size="small" />
                            ) : (
                              <>
                                <Text
                                  style={[
                                    styles.statusText,
                                    { color: online ? '#22c55e' : recoverable ? '#f59e0b' : colors.textMuted },
                                  ]}
                                >
                                  {statusText}
                                </Text>
                                {recoverable ? (
                                  <View style={styles.resumePill}>
                                    <RotateCcw color="#f59e0b" size={12} />
                                    <Text style={styles.resumePillText}>{t('live.resume')}</Text>
                                  </View>
                                ) : (
                                  <ChevronRight color={colors.textMuted} size={15} />
                                )}
                              </>
                            )}
                          </View>
                        </Pressable>
                      </SwipeRow>
                    )
                  })}
                </View>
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

      <Modal visible={createOpen} transparent animationType="fade" onRequestClose={() => { setCreateOpen(false); setRuntimeOpen(false) }}>
        <Pressable style={styles.backdrop} onPress={() => setCreateOpen(false)}>
          <View style={styles.dialog}>
            <Text style={styles.dialogTitle}>{t('live.newTitle')}</Text>
            <Text style={styles.sectionLabel}>{t('live.hostLabel')}</Text>
            {machines.map((machine) => (
              <Pressable
                key={machine.id}
                style={[styles.agentRow, machine.id === machineId && styles.agentActive]}
                onPress={() => {
                  setMachineId(machine.id)
                  const options = (machine.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
                  const preferred = options.find((runtime) =>
                    agents.some((agent) => agent.backend === runtime.id && (!agent.machineId || agent.machineId === machine.id)),
                  )
                  setRuntimeId((preferred ?? options[0])?.id ?? '')
                  setRuntimeOpen(false)
                }}
              >
                <Text style={styles.agentName}>{machine.name}</Text>
                <Text style={styles.agentMeta}>{machine.status}</Text>
              </Pressable>
            ))}
            <Text style={styles.sectionLabel}>{t('live.runtimeLabel')}</Text>
            <Pressable style={styles.dropdown} onPress={() => setRuntimeOpen((open) => !open)}>
              <View style={{ flex: 1 }}>
                <Text style={styles.agentName}>{selectedRuntime?.name ?? t('live.selectRuntime')}</Text>
                <Text style={styles.agentMeta}>
                  {selectedRuntime ? selectedRuntime.version || selectedRuntime.id : t('live.selectRuntime')}
                </Text>
              </View>
              <ChevronDown color={colors.textMuted} size={17} />
            </Pressable>
            {runtimeOpen && (
              <View style={styles.dropdownMenu}>
                {runtimeOptions.map((runtime) => (
                  <Pressable
                    key={runtime.id}
                    style={[styles.dropdownItem, runtime.id === runtimeId && styles.dropdownItemActive]}
                    onPress={() => {
                      setRuntimeId(runtime.id)
                      setRuntimeOpen(false)
                    }}
                  >
                    <View style={{ flex: 1 }}>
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
            {!selectedAgent && runtimeId ? <Text style={styles.warn}>{t('live.noRuntimeAgent')}</Text> : null}
            <TextInput
              value={title}
              onChangeText={setTitle}
              placeholder={t('live.hostName')}
              placeholderTextColor={colors.textMuted}
              style={styles.input}
            />
            <Pressable style={styles.folderButton} onPress={() => void openFolder(cwd)}>
              <Text style={styles.folderLabel}>{t('live.chooseFolder')}</Text>
              <Text style={styles.folderPath} numberOfLines={1}>
                {cwd || t('live.selectFolder')}
              </Text>
            </Pressable>
            <Pressable
              style={[styles.historyButton, !cwd.trim() && styles.disabled]}
              disabled={!cwd.trim()}
              onPress={() => void openHistory()}
            >
              <Text style={styles.historyButtonText}>{t('live.resumeHistory')}</Text>
              <Text style={styles.folderPath} numberOfLines={1}>
                {cwd ? `${t('live.resumeHistoryHint')} · ${cwd}` : t('live.selectFolderFirst')}
              </Text>
            </Pressable>
            <View style={styles.dialogActions}>
              <Pressable style={styles.cancel} onPress={() => setCreateOpen(false)}>
                <Text style={styles.cancelText}>{t('common.cancel')}</Text>
              </Pressable>
              <Pressable
                style={[styles.create, (!selectedAgent || creating) && styles.disabled]}
                disabled={!selectedAgent || creating}
                onPress={() => void create()}
              >
                <Text style={styles.createText}>{creating ? t('live.starting') : t('live.start')}</Text>
              </Pressable>
            </View>
          </View>
        </Pressable>
      </Modal>

      <Modal visible={historyOpen} transparent animationType="fade" onRequestClose={() => setHistoryOpen(false)}>
        <Pressable style={styles.backdrop} onPress={() => setHistoryOpen(false)}>
          <View style={styles.dialog}>
            <Text style={styles.dialogTitle}>{t('live.resumeHistory')}</Text>
            <ScrollView style={styles.historyList}>
              {historyLoading ? <ActivityIndicator color={colors.textMuted} /> : null}
              {historyItems.map((entry) => (
                <Pressable key={`${entry.agent}-${entry.id}`} style={styles.historyRow} onPress={() => void resumeHistory(entry)}>
                  <Text style={styles.agentName} numberOfLines={1}>{entry.title}</Text>
                  <Text style={styles.agentMeta} numberOfLines={1}>{entry.agent} · {entry.cwd}</Text>
                </Pressable>
              ))}
              {!historyLoading && historyItems.length === 0 ? <Text style={styles.warn}>{t('live.noHistory')}</Text> : null}
            </ScrollView>
            <View style={styles.dialogActions}>
              <Pressable style={styles.cancel} onPress={() => setHistoryOpen(false)}>
                <Text style={styles.cancelText}>{t('common.cancel')}</Text>
              </Pressable>
            </View>
          </View>
        </Pressable>
      </Modal>

      <Modal visible={folderOpen} transparent animationType="fade" onRequestClose={() => setFolderOpen(false)}>
        <Pressable style={styles.backdrop} onPress={() => setFolderOpen(false)}>
          <View style={styles.dialog}>
            <Text style={styles.dialogTitle}>{t('live.chooseFolder')}</Text>
            <Text style={styles.folderPath}>{folder?.path || t('live.selectFolder')}</Text>
            {folder?.parent ? (
              <Pressable style={styles.agentRow} onPress={() => void openFolder(folder.parent)}>
                <Text style={styles.agentName}>.. {t('live.parentFolder')}</Text>
              </Pressable>
            ) : null}
            <ScrollView style={styles.folderList}>
              {folderLoading ? <ActivityIndicator color={colors.textMuted} /> : null}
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
              <Pressable style={styles.cancel} onPress={() => setFolderOpen(false)}>
                <Text style={styles.cancelText}>{t('common.cancel')}</Text>
              </Pressable>
              <Pressable
                style={[styles.create, !folder?.path && styles.disabled]}
                disabled={!folder?.path}
                onPress={() => {
                  if (!folder?.path) return
                  setCwd(folder.path)
                  setFolderOpen(false)
                }}
              >
                <Text style={styles.createText}>{t('live.useFolder')}</Text>
              </Pressable>
            </View>
          </View>
        </Pressable>
      </Modal>
    </Screen>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    header: {
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: 20,
      paddingVertical: 12,
      borderBottomWidth: 1,
      borderBottomColor: c.border,
    },
    headerText: { flex: 1 },
    newButton: { borderRadius: 7, backgroundColor: c.accent, paddingHorizontal: 12, paddingVertical: 8 },
    newButtonText: { color: c.accentText, fontSize: 11, fontWeight: '600' },
    brand: { color: c.textMuted, fontSize: 10, letterSpacing: 2, textTransform: 'uppercase' },
    title: { color: c.text, fontSize: 20, fontWeight: '600', marginTop: 2 },
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24 },
    empty: { color: c.textMuted, fontSize: 13, textAlign: 'center' },
    list: { padding: 16, gap: 14, paddingBottom: 120 },
    group: { gap: 8 },
    groupHeader: { flexDirection: 'row', alignItems: 'center', gap: 6, paddingHorizontal: 4 },
    groupTitle: { color: c.textMuted, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1, flex: 1 },
    onlineText: { color: '#22c55e', fontSize: 10, fontWeight: '600' },
    rows: {
      borderTopWidth: StyleSheet.hairlineWidth,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderColor: c.border,
    },
    row: { flexDirection: 'row', alignItems: 'center', gap: 10, paddingHorizontal: 8, paddingVertical: 12 },
    runtimeIcon: {
      width: 34,
      height: 34,
      borderRadius: 8,
      borderWidth: StyleSheet.hairlineWidth,
      borderColor: c.border,
      alignItems: 'center',
      justifyContent: 'center',
    },
    rowBody: { flex: 1, minWidth: 0 },
    rowTitle: { color: c.text, fontSize: 14 },
    rowMeta: { color: c.textMuted, fontSize: 11, marginTop: 3 },
    rowStatus: { flexDirection: 'row', alignItems: 'center', gap: 4 },
    statusText: { fontSize: 10, fontWeight: '600' },
    resumePill: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 3,
      borderRadius: 5,
      backgroundColor: '#f59e0b22',
      paddingHorizontal: 6,
      paddingVertical: 3,
    },
    resumePillText: { color: '#f59e0b', fontSize: 9.5, fontWeight: '600' },
    backdrop: { flex: 1, backgroundColor: 'rgba(0,0,0,0.55)', justifyContent: 'center', padding: 24 },
    dialog: { borderRadius: 12, borderWidth: 1, borderColor: c.border, backgroundColor: c.surface, padding: 18, gap: 8 },
    dialogTitle: { color: c.text, fontSize: 16, fontWeight: '600', marginBottom: 4 },
    historyButton: {
      borderRadius: 7,
      borderWidth: 1,
      borderColor: c.border,
      backgroundColor: c.surfaceAlt,
      paddingHorizontal: 10,
      paddingVertical: 8,
    },
    historyButtonText: { color: c.text, fontSize: 12, textAlign: 'center' },
    historyList: { maxHeight: 380 },
    historyRow: { borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: c.border, paddingVertical: 9 },
    sectionLabel: { color: c.textMuted, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1, marginTop: 4 },
    agentRow: { borderRadius: 8, borderWidth: 1, borderColor: c.border, padding: 10 },
    agentActive: { borderColor: c.borderStrong, backgroundColor: c.surfaceAlt },
    dropdown: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.borderStrong,
      backgroundColor: c.surfaceAlt,
      paddingHorizontal: 12,
      paddingVertical: 10,
    },
    dropdownMenu: {
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.borderStrong,
      backgroundColor: c.surface,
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
    dropdownItemActive: { backgroundColor: c.surfaceAlt },
    agentName: { color: c.text, fontSize: 13 },
    agentMeta: { color: c.textMuted, fontSize: 10.5, marginTop: 2 },
    warn: { color: c.textMuted, fontSize: 11 },
    input: {
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.borderStrong,
      backgroundColor: c.surfaceAlt,
      color: c.text,
      paddingHorizontal: 12,
      paddingVertical: 10,
      fontSize: 13,
      marginTop: 4,
    },
    dialogActions: { flexDirection: 'row', justifyContent: 'flex-end', gap: 10, marginTop: 8 },
    cancel: { borderRadius: 7, paddingHorizontal: 12, paddingVertical: 9 },
    cancelText: { color: c.textMuted, fontSize: 12 },
    create: { borderRadius: 7, backgroundColor: c.accent, paddingHorizontal: 14, paddingVertical: 9 },
    createText: { color: c.accentText, fontSize: 12, fontWeight: '600' },
    disabled: { opacity: 0.5 },
    folderButton: {
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.borderStrong,
      backgroundColor: c.surfaceAlt,
      paddingHorizontal: 12,
      paddingVertical: 9,
    },
    folderLabel: { color: c.textMuted, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1 },
    folderPath: { color: c.text, fontSize: 12, marginTop: 4 },
    folderList: { maxHeight: 420 },
  })
