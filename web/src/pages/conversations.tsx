import { useEffect, useMemo, useRef, useState, type MouseEvent } from 'react'
import { directModes, type DirectMode } from '../lib/directSelection'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'react-router-dom'
import { Archive, Folder, FolderTree, GitCompare, Globe, MessageSquare, PencilLine, Plus, Power, Search, ShieldCheck, SquareTerminal, Trash2, X } from 'lucide-react'
import { api, type Conversation, type Machine, type DirectoryListing, type RuntimeInfo, type TerminalSession } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { useI18n, formatDateTime } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Button } from '../components/ui/button'
import { confirmAction } from '../components/ui/ask'
import { ContextMenu, DropdownMenuItem } from '../components/ui/dropdown-menu'
import { RenameInput } from '../components/ui/rename-input'
import { terminalCLIs } from '../lib/terminal-launch'
import { Segmented } from '../components/ui/segmented'
import { Checkbox } from '../components/ui/checkbox'
import { Input } from '../components/ui/input'
import { Dialog, DialogContent } from '../components/ui/dialog'
import { Experimental } from '../components/experimental'
import { ChangesPanel } from '../components/changes-panel'
import { FilesPanel, refreshFolder } from '../components/files-panel'
import { PreviewPanel, type OnPick } from '../components/preview-panel'
import { pickedLine, pickedNote } from '../lib/preview'
import { ResizeHandle } from '../components/ui/resize-handle'
import { LiveSessionChat } from '../components/live-session-chat'
import { AgentIcon, registryIdsByBackend } from '../components/agent-icon'
import { MachineSelect, OsIcon, RuntimeSelect, StatusDot } from '../components/host-select'
import { errorMessage } from '../lib/errors'
import { desktopApi } from '../lib/desktop'
import { isLocalHost } from '../lib/hosts'
import { isDesktopRuntime, isMacPlatform } from '../components/app-topbar'
import { usePagedList } from '../lib/use-paged'
import { mainProgramStatus, ProgramStatusBadge, TerminalPanel } from '../components/terminal-panel'
import { TerminalSplitMenu } from '../components/terminal-split-menu'
import { readSplits, withSplit } from '../lib/terminal-split'
import { DirectTabs, type DirectTab } from '../components/direct-tabs'
import { afterClosing, keepAlive, readLayout, readTabs, terminalNumbers, withTab } from '../lib/direct-tabs'

// Runtimes that start as a chat, or in a terminal when their CLI is installed.
// Older planes only offer their implicit protocol for ready runtimes.
const directRuntimes = (machine: Machine | undefined, catalog: RuntimeInfo[]) => {
  const programs = terminalCLIs(machine, catalog)
  return (machine?.runtimeDetails ?? []).filter((runtime) =>
    runtime.directTransports?.length || runtime.status === 'ready' || programs.some(({ id }) => id === runtime.id))
}
const NO_CATALOG: RuntimeInfo[] = []
const MODE_HINTS = { terminal: 'live.terminalModeHint', native: 'live.nativeModeHint', acp: 'live.acpModeHint' } as const

// A selected terminal is kept in the same selection as conversations, under
// this prefix, so picking one replaces the other.
const TERMINAL = 'terminal:'
// Idle and unknown stay unlabeled: the dot already says online or not.
const stateTone: Record<string, string> = {
  starting: 'text-info',
  working: 'text-info',
  waiting: 'text-warn',
  input: 'text-warn',
  paused: 'text-warn',
  completed: 'text-ok',
  failed: 'text-err',
}
const stateDot: Record<string, string> = {
  starting: 'bg-info',
  working: 'bg-info',
  waiting: 'bg-warn',
  input: 'bg-warn',
  paused: 'bg-warn',
  completed: 'bg-ok',
  failed: 'bg-err',
}

const RECENT_KEY = 'direct.recent'
const TABS_KEY = 'direct.tabs'
const SPLIT_KEY = 'direct.split'

export default function ConversationsPage() {
  const { t } = useI18n()
  const qc = useQueryClient()
  // Only what is created here belongs to the current workspace; the page shows every workspace's.
  const { workspaceId } = useWorkspace()
  // ?terminal= opens that terminal, as notifications about it link here.
  const [searchParams, setSearchParams] = useSearchParams()
  const linkedTerminal = searchParams.get('terminal')
  const linkedConversation = searchParams.get('conversation')
  const linked = linkedTerminal ? TERMINAL + linkedTerminal : (linkedConversation ?? '')
  // Kept per workspace before; what the current one had open carries over.
  const readSaved = (key: string) => localStorage.getItem(key) ?? localStorage.getItem(`${key}:${workspaceId}`)
  const [tabbed] = useState(() => readLayout() === 'tabs')
  // What this device had open; null on the first visit, which opens the latest conversation.
  const remembered = useRef(readTabs(readSaved(TABS_KEY)))
  const [selected, setSelected] = useState(() =>
    linked || (tabbed && remembered.current?.length === 0 ? '' : readSaved(RECENT_KEY) || ''))
  const [tabs, setTabs] = useState(() => remembered.current ?? [])
  useEffect(() => {
    if (selected) setTabs((open) => withTab(open, selected))
  }, [selected])
  useEffect(() => {
    // The list shows everything, so what it opened is no choice of tabs to keep.
    if (!tabbed) return
    // Nothing to remember until something has been open.
    if (tabs.length > 0 || localStorage.getItem(TABS_KEY)) localStorage.setItem(TABS_KEY, JSON.stringify(tabs))
  }, [tabbed, tabs])
  const [splits, setSplits] = useState(() => readSplits(readSaved(SPLIT_KEY)))
  // Terminals this page opened, which the list may not have yet.
  const opened = useRef(new Set<string>())
  useEffect(() => {
    if (!linked) return
    setSelected(linked)
    setSearchParams((params) => {
      params.delete('terminal')
      params.delete('conversation')
      return params
    }, { replace: true })
  }, [linked, setSearchParams])
  // The item whose name is being edited, and the one right-clicked.
  const [renaming, setRenaming] = useState('')
  const [menu, setMenu] = useState<{ key: string; x: number; y: number } | null>(null)
  const [query, setQuery] = useState('')
  const [machineFilter, setMachineFilter] = useState('all')
  const [createOpen, setCreateOpen] = useState(false)
  // What the new-item dialog starts: a conversation or a terminal.
  const [createKind, setCreateKind] = useState<'conversation' | 'terminal'>('conversation')
  // What shows beside a conversation: its folder's changes, files or shell, or a dev server. A terminal has the files and the dev server.
  const [chosenSide, setSide] = useState<'' | 'changes' | 'files' | 'preview' | 'terminal'>('')
  // Dragged widths of the side panels, kept per kind on this device.
  const sideRef = useRef<HTMLDivElement>(null)
  // Where an element picked in the preview goes: the message being written, or the shell.
  const addText = useRef<((text: string) => void) | null>(null)
  const pasteText = useRef<((text: string) => boolean) | null>(null)
  const pickToChat: OnPick = (wish, port, element) => {
    addText.current?.(pickedNote(wish, port, element))
    return !!addText.current
  }
  const pickToTerminal: OnPick = (wish, port, element) => pasteText.current?.(pickedLine(wish, port, element)) ?? false
  const sectionRef = useRef<HTMLElement>(null)
  const [sideWidth, setSideWidth] = useState<Record<string, number>>(() => {
    try {
      return JSON.parse(localStorage.getItem('direct.sideWidth') ?? '{}') as Record<string, number>
    } catch {
      return {}
    }
  })
  const resizeSide = (width: number) => {
    if (!side) return
    // The conversation keeps room for its header and composer.
    const room = (sectionRef.current?.getBoundingClientRect().width ?? width) - 320
    const next = { ...sideWidth, [side]: Math.round(Math.max(280, Math.min(width, room))) }
    setSideWidth(next)
    localStorage.setItem('direct.sideWidth', JSON.stringify(next))
  }
  const [machineId, setMachineId] = useState('')
  const [requestedMode, setRequestedMode] = useState<DirectMode>()
  const [runtimeId, setRuntimeId] = useState('')
  const [title, setTitle] = useState('')
  const [worktree, setWorktree] = useState(false)
  const [isolated, setIsolated] = useState(false)
  const [cwd, setCwd] = useState('')
  const folderRequest = useRef(0)
  const [folderOpen, setFolderOpen] = useState(false)
  const [folder, setFolder] = useState<DirectoryListing | null>(null)
  const [folderLoading, setFolderLoading] = useState(false)
  const [creating, setCreating] = useState(false)
  // Shown inline: the desktop webview does not implement window.alert.
  const [actionError, setActionError] = useState('')

  const { data: machinesData } = useQuery({ queryKey: ['machines'], queryFn: api.machines })
  // Shares the shell's attention query; its work list carries each
  // conversation's latest outcome (completed, failed, paused) as well.
  const { data: attention } = useQuery({
    queryKey: ['attention', 'all', 'mine'],
    queryFn: () => api.attention('all', true),
    refetchInterval: 3000,
  })
  const workStates = useMemo(
    () => new Map((attention?.work ?? []).filter((w) => w.kind === 'conversation').map((w) => [w.id, w.state])),
    [attention],
  )
  const machines = machinesData?.items ?? []
  const { data: runtimeCatalog, isLoading: loadingCatalog } = useQuery({ queryKey: ['runtimes'], queryFn: api.runtimes })
  const catalog = runtimeCatalog?.items ?? NO_CATALOG
  const registryIds = registryIdsByBackend(catalog, machines)
  // Every workspace's: a machine's conversations are not one workspace's.
  const {
    items: conversations,
    isLoading: loadingChats,
    refetch,
    hasMore,
    loadingMore,
    loadMore,
  } = usePagedList(['conversations', 'all'], (cursor) => api.conversations('all', cursor), {
    refetchInterval: 5000,
  })
  const selectedConversation = conversations.find((conversation) => conversation.id === selected)
  // One opened by a link may be older than what is loaded.
  const missing = selected !== '' && !selected.startsWith(TERMINAL) && !selectedConversation
  useEffect(() => {
    if (missing && hasMore && !loadingMore) loadMore()
  }, [missing, hasMore, loadingMore, loadMore])
  const selectedTerminalId = selected.startsWith(TERMINAL) ? selected.slice(TERMINAL.length) : ''

  // Terminals not tied to an agent session: those opened here and machines'
  // own, and those an archived session left running a program. An ended one
  // is gone with its shell.
  const { data: terminalData, refetch: refetchTerminals } = useQuery({
    queryKey: ['terminal-sessions'],
    queryFn: api.listTerminalSessions,
    refetchInterval: 5000,
  })
  const terminals = useMemo(
    () =>
      (terminalData?.items ?? []).filter(
        (terminal) =>
          (!terminal.agentSessionId || terminal.sessionArchived) &&
          (terminal.status === 'pending' || terminal.status === 'running'),
      ),
    [terminalData],
  )
  const numbers = useMemo(() => terminalNumbers(terminals), [terminals])
  const withNumber = (name: string, id: string) => (numbers.has(id) ? `${name} ${numbers.get(id)}` : name)
  const terminalName = (terminal: TerminalSession) =>
    terminal.name || withNumber(mainProgramStatus(terminal.programStatus)?.app || terminal.shell || t('terminal.title'), terminal.id)
  const openTerminal = terminals.find((terminal) => terminal.id === selectedTerminalId)
  const split = openTerminal ? (terminals.find((terminal) => terminal.id === splits[selectedTerminalId])?.id ?? '') : ''
  const recentTerminals = useRef<string[]>([])
  recentTerminals.current = keepAlive(
    recentTerminals.current,
    [selectedTerminalId, split],
    new Set([...tabs.filter((key) => key.startsWith(TERMINAL)).map((key) => key.slice(TERMINAL.length)), ...Object.values(splits)]),
  )
  // Sorted, so using one does not move the others in the page.
  const aliveTerminals = [...recentTerminals.current].sort()
  const setSplit = (id: string, other: string) => {
    const next = withSplit(splits, id, other, terminals.map((terminal) => terminal.id))
    localStorage.setItem(SPLIT_KEY, JSON.stringify(next))
    setSplits(next)
  }
  const splitNew = async (beside: TerminalSession) => {
    setActionError('')
    try {
      const created = await api.createTerminalSession({ workspaceId: beside.workspaceId, machineId: beside.machineId, cwd: beside.cwd, cols: 120, rows: 32 })
      opened.current.add(created.id)
      await refetchTerminals()
      setSplit(beside.id, created.id)
    } catch (error) {
      setActionError(errorMessage(error))
    }
  }
  // Ended terminals keep their output; the latest stay listed to read back
  // and reopen in the same place.
  const endedTerminals = useMemo(
    () =>
      (terminalData?.items ?? [])
        .filter((terminal) => !terminal.agentSessionId && (terminal.status === 'exited' || terminal.status === 'closed'))
        .filter((terminal) => machineFilter === 'all' || terminal.machineId === machineFilter)
        .filter((terminal) => {
          const text = query.trim().toLowerCase()
          return !text || `${terminal.name ?? ''} ${terminal.shell} ${terminal.cwd ?? ''}`.toLowerCase().includes(text)
        })
        .sort((a, b) => (b.lastSeenAt ?? b.createdAt).localeCompare(a.lastSeenAt ?? a.createdAt))
        .slice(0, 20),
    [terminalData, machineFilter, query],
  )
  const { data: liveData, refetch: refetchHosts } = useQuery({
    queryKey: ['live-hosts'],
    queryFn: api.liveHosts,
    refetchInterval: 5000,
  })
  const liveHosts = liveData?.items ?? []
  const allTerminals = terminalData?.items ?? []
  // Without a folder there are no files to show.
  const shownFolder = (selectedTerminalId ? allTerminals.find((terminal) => terminal.id === selectedTerminalId) : selectedConversation)?.cwd
  const side = chosenSide === 'files' ? (shownFolder ? chosenSide : '')
    : chosenSide === 'preview' ? (selectedConversation || selectedTerminalId ? chosenSide : '')
      : selectedConversation ? chosenSide : ''
  const sideTerminal = side === 'terminal'
  const describeTab = (key: string): DirectTab[] => {
    if (key.startsWith(TERMINAL)) {
      const terminal = allTerminals.find((item) => TERMINAL + item.id === key)
      if (!terminal) return []
      const program = mainProgramStatus(terminal.programStatus)
      const open = terminal.status === 'running' || terminal.status === 'pending'
      const tone = open && program ? { blocked: 'bg-warn', error: 'bg-err', working: 'bg-info', done: 'bg-ok', idle: 'bg-ok' }[program.state] : undefined
      return [{
        key,
        icon: <SquareTerminal className="h-3.5 w-3.5 shrink-0" />,
        // The folder's own name: a longer path would push the number out of the tab.
        name: terminal.name || withNumber(program?.app || (terminal.cwd ? terminal.cwd.split(/[\\/]/).filter(Boolean).at(-1) || terminal.cwd : terminal.shell || t('terminal.title')), terminal.id),
        hint: [machines.find((machine) => machine.id === terminal.machineId)?.name, terminal.cwd].filter(Boolean).join(' · '),
        dot: tone ?? (open ? 'bg-ok' : 'bg-muted/40'),
        state: open && program && program.state !== 'idle' ? t(`terminal.program.${program.state}`) : t(open ? 'status.running' : 'live.closed'),
      }]
    }
    const conversation = conversations.find((item) => item.id === key)
    if (!conversation) return []
    const online = conversation.online ?? Boolean(conversation.hostId && liveHosts.some((host) => host.id === conversation.hostId))
    const activity = online ? conversation.activity : undefined
    const work = workStates.get(conversation.id)
    const state = work && work in stateTone ? work : activity
    return [{
      key,
      icon: <AgentIcon registryId={registryIds.get(conversation.runtimeId)} name={conversation.runtimeId} className="h-3.5 w-3.5 shrink-0" />,
      name: conversation.title,
      hint: [machines.find((machine) => machine.id === conversation.machineId)?.name, conversation.guestName && t('guests.named', { name: conversation.guestName }), conversation.isolated && t('live.isolated'), conversation.cwd].filter(Boolean).join(' · '),
      dot: state && stateDot[state] ? stateDot[state] : online ? 'bg-ok' : 'bg-muted/40',
      state: state && state in stateTone ? t(`work.${state}`) : t(online ? 'live.online' : conversation.status === 'closed' ? 'live.closed' : 'live.offlineStatus'),
    }]
  }
  const shownTabs = tabs.flatMap(describeTab)
  const otherTabs = tabbed
    ? [...terminals.map((terminal) => TERMINAL + terminal.id), ...conversations.map((conversation) => conversation.id)]
        .filter((key) => !tabs.includes(key))
        .flatMap(describeTab)
    : []
  const closeTab = (key: string) => {
    if (key === selected) setSelected(afterClosing(shownTabs.map((tab) => tab.key), key))
    setTabs((open) => open.filter((item) => item !== key))
  }
  const eligible = useMemo(() => machines.filter((machine) =>
    machine.status === 'online' && (createKind === 'terminal'
      ? !machine.labels?.includes('terminal=off')
      : directRuntimes(machine, catalog).length > 0),
  ), [machines, createKind, catalog])
  const selectedMachine = eligible.find((machine) => machine.id === machineId)
  const program = terminalCLIs(selectedMachine, catalog).find((item) => item.id === runtimeId)
  const runtimeOptions = directRuntimes(selectedMachine, catalog)
  const selectedRuntime = runtimeOptions.find((runtime) => runtime.id === runtimeId)
  const { modes, mode } = directModes(selectedRuntime, Boolean(program), requestedMode)
  const isolate = mode !== 'terminal' && isolated && Boolean(selectedRuntime?.canIsolate)
  const modeName = (item: DirectMode) => t(item === 'terminal' ? 'terminal.title' : item === 'native' ? 'live.native' : 'live.acp')

  const selectedHostOnline = Boolean(
    selectedConversation?.hostId && liveHosts.some((host) => host.id === selectedConversation.hostId),
  )
  const { data: transcript, isFetchedAfterMount: transcriptFresh } = useQuery({
    queryKey: ['conversation', selected],
    queryFn: () => api.conversation(selected),
    // A stopped conversation still shows what was said.
    enabled: Boolean(selectedConversation),
  })
  // The message that resumed a conversation, sent once its session is up.
  const [pendingInput, setPendingInput] = useState<string[]>([])
  const [resuming, setResuming] = useState(false)
  useEffect(() => {
    if (selectedHostOnline) {
      setPendingInput([])
      setResuming(false)
    }
  }, [selectedHostOnline])
  useEffect(() => {
    setPendingInput([])
    setResuming(false)
  }, [selected])

  useEffect(() => {
    if (!createOpen) return
    if (!selectedMachine) {
      setMachineId(eligible[0]?.id ?? '')
      setCwd('')
    }
    if (createKind === 'conversation' && !selectedRuntime) {
      setRuntimeId(directRuntimes(selectedMachine ?? eligible[0], catalog)[0]?.id ?? '')
    }
  }, [createOpen, createKind, eligible, selectedMachine, selectedRuntime, catalog])

  useEffect(() => {
    setRequestedMode(undefined)
  }, [createOpen, machineId, runtimeId])

  // Machine refresh can replace the selection while a native or remote chooser is open.
  useEffect(() => {
    folderRequest.current++
    setFolderOpen(false)
    setFolder(null)
    setFolderLoading(false)
  }, [machineId, createOpen, createKind])

  useEffect(() => {
    if (selected && (selectedConversation || terminalData?.items?.some(t => t.id === selectedTerminalId))) {
      localStorage.setItem(RECENT_KEY, selected)
    }
    if (selectedTerminalId) {
      // Keep a terminal selected that the list has not caught up with yet.
      if (terminalData && !opened.current.has(selectedTerminalId) && !(terminalData.items ?? []).some((terminal) => terminal.id === selectedTerminalId)) closeTab(selected)
      return
    }
    if (!selected && (!tabbed || !remembered.current) && conversations.length > 0) {
      remembered.current = []
      setSelected(conversations[0].id)
    }
    if (!loadingChats && !loadingMore && !hasMore && selected && !conversations.some((conversation) => conversation.id === selected)) closeTab(selected)
  }, [tabbed, conversations, selected, selectedTerminalId, terminalData, loadingChats, loadingMore, hasMore, selectedConversation])

  const filtered = useMemo(() => {
    const text = query.trim().toLowerCase()
    return conversations.filter((conversation) => {
      if (machineFilter !== 'all' && conversation.machineId !== machineFilter) return false
      if (!text) return true
      return `${conversation.title} ${conversation.runtimeId} ${conversation.cwd ?? ''}`.toLowerCase().includes(text)
    })
  }, [conversations, query, machineFilter])

  const filteredTerminals = useMemo(() => {
    const text = query.trim().toLowerCase()
    return terminals.filter((terminal) => {
      if (machineFilter !== 'all' && terminal.machineId !== machineFilter) return false
      if (!text) return true
      const program = mainProgramStatus(terminal.programStatus)
      return `${terminal.shell} ${terminal.cwd ?? ''} ${program?.app ?? ''}`.toLowerCase().includes(text)
    })
  }, [terminals, query, machineFilter])

  const groups = useMemo(() => {
    const map = new Map<string, { conversations: Conversation[]; terminals: TerminalSession[] }>()
    const group = (key: string) => {
      const found = map.get(key) ?? { conversations: [], terminals: [] }
      map.set(key, found)
      return found
    }
    for (const conversation of filtered) group(conversation.machineId || '-').conversations.push(conversation)
    for (const terminal of filteredTerminals) group(terminal.machineId || '-').terminals.push(terminal)
    return [...map.entries()]
  }, [filtered, filteredTerminals])

  const newTerminal = () => {
    setActionError('')
    setCreateKind('terminal')
    setCreateOpen(true)
  }
  const newConversation = () => {
    setActionError('')
    setWorktree(false)
    setIsolated(false)
    setCreateKind('conversation')
    setCreateOpen(true)
  }

  // A browser keeps these keys for its own tabs.
  const tabKeys = shownTabs.map((tab) => tab.key).join('\n')
  useEffect(() => {
    if (!tabbed || !isDesktopRuntime()) return
    const onKey = (event: KeyboardEvent) => {
      const modifier = isMacPlatform() ? event.metaKey && !event.ctrlKey : event.ctrlKey && !event.metaKey
      if (!modifier || event.shiftKey || event.altKey || !/^[1-9]$/.test(event.key)) return
      event.preventDefault()
      const key = tabKeys.split('\n')[Number(event.key) - 1]
      if (key) setSelected(key)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [tabbed, tabKeys])

  /** A plain shell, or the CLI that `shell` names. */
  const createTerminal = async (shell?: string) => {
    if (!selectedMachine) return
    setCreating(true)
    setActionError('')
    try {
      const created = await api.createTerminalSession({ workspaceId, machineId, shell, name: (shell && title.trim()) || undefined, cwd: cwd.trim(), cols: 120, rows: 32 })
      opened.current.add(created.id)
      await refetchTerminals()
      setCreateOpen(false)
      setTitle('')
      setSelected(TERMINAL + created.id)
    } catch (error) {
      setActionError(errorMessage(error))
    } finally {
      setCreating(false)
    }
  }

  const closeTerminal = async (terminal: TerminalSession) => {
    try {
      await api.closeTerminalSession(terminal.id)
      closeTab(TERMINAL + terminal.id)
      void refetchTerminals()
    } catch (error) {
      setActionError(errorMessage(error))
    }
  }

  const create = async () => {
    if (!selectedMachine || !selectedRuntime) return
    if (mode === 'terminal') return createTerminal(program?.shell)
    setCreating(true)
    setActionError('')
    try {
      if ((worktree || isolate) && !cwd.trim()) return await chooseFolder()
      const open = worktree && !isolate ? api.openWorktreeConversation : api.openConversation
      const created = await open({
        workspaceId,
        machineId,
        runtimeId,
        ...(isolate ? { isolated: true } : mode ? { transport: mode } : {}),
        title: title.trim() || `${selectedRuntime?.name ?? runtimeId} chat`,
        cwd: cwd.trim(),
      })
      // Select it only once the list knows it, or the selection is dropped.
      await Promise.all([refetch(), refetchHosts()])
      setCreateOpen(false)
      setTitle('')
      setSelected(created.id)
    } catch (error) {
      setActionError(errorMessage(error))
    } finally {
      setCreating(false)
    }
  }

  const closeConversation = async (conversation: Conversation) => {
    try {
      // A closed conversation's trash button removes it from the list.
      await api.closeConversation(conversation.id, conversation.status === 'closed')
      closeTab(conversation.id)
      void refetch()
    } catch (error) {
      setActionError(errorMessage(error))
    }
  }

  // From its own header it stays open, ready to be resumed.
  const stopConversation = async (conversation: Conversation) => {
    if (!(await confirmAction({ action: t('live.stop'), message: t('live.stopConfirm'), danger: true }))) return
    try {
      await api.closeConversation(conversation.id)
      void refetch()
    } catch (error) {
      setActionError(errorMessage(error))
    }
  }

  const deleteConversation = async (conversation: Conversation) => {
    if (await confirmAction({ action: t('common.delete'), message: t('live.deleteConfirm'), danger: true })) {
      await closeConversation({ ...conversation, status: 'closed' })
    }
  }
  const endTerminal = async (terminal: TerminalSession) => {
    if (await confirmAction({ action: t('terminal.close'), message: t('flow.end'), danger: true })) await closeTerminal(terminal)
  }
  const openMenu = (event: MouseEvent, key: string) => {
    // In the field being edited, the system's own menu has paste.
    if (event.target instanceof HTMLInputElement) return
    event.preventDefault()
    setMenu({ key, x: event.clientX, y: event.clientY })
  }
  const renamed = async (key: string, name: string | null) => {
    try {
      if (name !== null && key.startsWith(TERMINAL)) {
        await api.renameTerminal(key.slice(TERMINAL.length), name)
        await refetchTerminals()
      } else if (name) {
        await api.renameConversation(key, name)
        await refetch()
      }
    } catch (error) {
      setActionError(errorMessage(error))
    } finally {
      setRenaming((current) => (current === key ? '' : current))
    }
  }
  const menuTerminal = menu ? allTerminals.find((terminal) => TERMINAL + terminal.id === menu.key) : undefined
  const menuConversation = menu ? conversations.find((conversation) => conversation.id === menu.key) : undefined
  const menuRunning = menuConversation && menuConversation.status !== 'closed' &&
    (menuConversation.online ?? Boolean(menuConversation.hostId && liveHosts.some((host) => host.id === menuConversation.hostId)))

  const resumeConversation = async (conversation: Conversation, text?: string) => {
    setResuming(true)
    if (text) setPendingInput([text])
    try {
      await api.resumeConversation(conversation.id)
      // The session has reached the plane once resume returns.
      await Promise.all([refetch(), refetchHosts()])
    } catch (error) {
      setResuming(false)
      setActionError(errorMessage(error))
    }
  }

  const conversationMachine = machines.find((machine) => machine.id === selectedConversation?.machineId)
  // Files on this computer can be anywhere, not only in the folder; their
  // paths only mean something to an agent on this same computer.
  const pickFiles = async (current?: string) => {
    try {
      const picked = await desktopApi.pickFiles({ title: t('live.attachFiles'), current })
      return picked.paths
    } catch (error) {
      setActionError(errorMessage(error))
      return []
    }
  }

  // This computer's folders come from the system chooser: a folder the user
  // picks there is one macOS lets the app read, Downloads included.
  const chooseFolder = async () => {
    if (selectedMachine && isLocalHost(selectedMachine)) {
      const request = ++folderRequest.current
      setActionError('')
      try {
        const picked = await desktopApi.pickDirectory({ title: t('live.chooseFolder'), current: cwd })
        if (request === folderRequest.current && picked.path) setCwd(picked.path)
      } catch (error) {
        if (request === folderRequest.current) setActionError(errorMessage(error))
      }
      return
    }
    void openFolder(cwd)
  }

  const openFolder = async (path: string) => {
    const request = ++folderRequest.current
    setFolderOpen(true)
    setFolderLoading(true)
    setActionError('')
    try {
      const listing = await api.directories(path, machineId)
      if (request === folderRequest.current) setFolder(listing)
    } catch (error) {
      if (request === folderRequest.current) setActionError(errorMessage(error))
    } finally {
      if (request === folderRequest.current) setFolderLoading(false)
    }
  }

  const problem = actionError && !createOpen && !folderOpen && (
    <p className="mx-3 mb-2 flex items-start gap-1 rounded border border-err/40 bg-err/10 px-2 py-1 text-xs text-err">
      <span className="min-w-0 flex-1 break-words">{actionError}</span>
      <Button size="icon-inline" variant="ghost" title={t('common.close')} aria-label={t('common.close')} type="button" onClick={() => setActionError('')}><X className="h-3.5 w-3.5" /></Button>
    </p>
  )

  return (
    <div className="flex h-full min-h-0">
      {menu && (menuTerminal || menuConversation) && (
        <ContextMenu at={menu} onClose={() => setMenu(null)}>
          <DropdownMenuItem onSelect={() => setRenaming(menu.key)}>
            <PencilLine className="h-3.5 w-3.5" /> {t('live.rename')}
          </DropdownMenuItem>
          {tabbed && (
            <DropdownMenuItem title={t('live.closeTab')} onSelect={() => closeTab(menu.key)}>
              <X className="h-3.5 w-3.5" /> {t('live.closeThisTab')}
            </DropdownMenuItem>
          )}
          {tabbed && shownTabs.length > 1 && (
            <DropdownMenuItem onSelect={() => { setTabs([menu.key]); setSelected(menu.key) }}>
              <X className="h-3.5 w-3.5" /> {t('live.closeOtherTabs')}
            </DropdownMenuItem>
          )}
          {menuTerminal && (menuTerminal.status === 'running' || menuTerminal.status === 'pending') && (
            <DropdownMenuItem danger onSelect={() => void endTerminal(menuTerminal)}>
              <Power className="h-3.5 w-3.5" /> {t('terminal.close')}
            </DropdownMenuItem>
          )}
          {menuConversation && (menuRunning ? (
            <DropdownMenuItem danger onSelect={() => void stopConversation(menuConversation)}>
              <Power className="h-3.5 w-3.5" /> {t('live.stop')}
            </DropdownMenuItem>
          ) : (
            <DropdownMenuItem danger onSelect={() => void deleteConversation(menuConversation)}>
              <Trash2 className="h-3.5 w-3.5" /> {t('live.deleteConversation')}
            </DropdownMenuItem>
          ))}
        </ContextMenu>
      )}
      {!tabbed && <aside className="flex w-[300px] shrink-0 flex-col border-r border-line">
        <div className="flex items-start justify-between gap-2 px-4 pb-2 pt-4">
          <div>
            <h1 className="text-lg font-semibold tracking-tight">{t('live.conversationsTitle')}</h1>
            <p className="mt-0.5 text-xs text-muted">
              {hasMore ? t('live.conversationCountMore', { count: conversations.length }) : t('live.conversationCount', { count: conversations.length })}
              {terminals.length > 0 && ` · ${t('live.terminalCount', { count: terminals.length })}`}
            </p>
          </div>
          <div className="flex gap-1">
            <Button
              variant="ghost"
              className="h-7"
              title={t('live.newTerminalTitle')}
              onClick={newTerminal}
            >
              <SquareTerminal className="h-3.5 w-3.5" /> {t('live.newTerminal')}
            </Button>
            <Button variant="primary" className="h-7" onClick={newConversation}>
              <Plus className="h-3.5 w-3.5" /> {t('live.start')}
            </Button>
          </div>
        </div>
        <div className="relative px-3 pb-2">
          <Search className="pointer-events-none absolute left-5 top-2 h-3.5 w-3.5 text-muted" />
          <Input className="pl-8" value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('live.searchConversations')} />
        </div>
        {problem}
        <div className="px-3 pb-2">
          <MachineSelect
            machines={machines}
            value={machineFilter}
            onChange={setMachineFilter}
            anyLabel={t('live.allHosts')}
            anyValue="all"
          />
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
          {groups.map(([groupMachineId, { conversations: items, terminals: groupTerminals }]) => {
            const machine = machines.find((item) => item.id === groupMachineId)
            return (
              <div key={groupMachineId} className="mb-2">
                <div className="flex items-center gap-1.5 px-2 py-1 text-xs uppercase tracking-wider text-dim">
                  <OsIcon labels={machine?.labels} className="h-3 w-3" />
                  <span className="truncate">{machine?.name ?? groupMachineId}</span>
                  <StatusDot online={machine?.status === 'online'} />
                </div>
                {items.map((conversation) => {
                  const runtime = machine?.runtimeDetails?.find((item) => item.id === conversation.runtimeId)
                  const online = conversation.online ?? Boolean(conversation.hostId && liveHosts.some((host) => host.id === conversation.hostId))
                  const activity = online ? conversation.activity : undefined
                  const work = workStates.get(conversation.id)
                  const state = work && work in stateTone ? work : activity
                  const editing = renaming === conversation.id
                  const Row = editing ? 'div' : 'button'
                  return (
                    <Row
                      key={conversation.id}
                      onClick={() => setSelected(conversation.id)}
                      onContextMenu={(event: MouseEvent) => openMenu(event, conversation.id)}
                      className={cn(
                        'group mb-0.5 flex w-full items-start gap-2 rounded-md px-2 py-2 text-left',
                        selected === conversation.id ? 'bg-panel2 text-fg' : 'text-muted hover:bg-panel2/50 hover:text-fg',
                      )}
                    >
                      <AgentIcon
                        registryId={registryIds.get(conversation.runtimeId)}
                        name={runtime?.name ?? conversation.runtimeId}
                        className="mt-0.5 h-3.5 w-3.5 text-fg/80"
                      />
                      <span className="min-w-0 flex-1">
                        <span className="flex items-center gap-1.5">
                          {editing
                            ? <RenameInput value={conversation.title} label={t('live.rename')} onDone={(name) => void renamed(conversation.id, name)} />
                            : <span className="truncate text-sm" onDoubleClick={() => setRenaming(conversation.id)}>{conversation.title}</span>}
                          <span
                            title={online ? t('live.online') : conversation.status === 'closed' ? t('live.closed') : t('live.offlineStatus')}
                            className={cn(
                              'h-1.5 w-1.5 shrink-0 rounded-full',
                              activity === 'waiting' ? 'bg-warn' : activity === 'working' ? 'bg-info' : online ? 'bg-ok' : 'bg-muted/40',
                            )}
                          />
                          {state && (
                            <span className={cn('ml-auto shrink-0 text-xs', stateTone[state])}>
                              {t(`work.${state}`)}
                            </span>
                          )}
                        </span>
                        <span className="mt-0.5 flex items-center gap-1 truncate text-xs text-muted" title={conversation.cwd || undefined}>
                          {conversation.isolated && <ShieldCheck className="h-3 w-3 shrink-0" aria-label={t('live.isolated')} />}
                          {conversation.guestName && <span className="shrink-0">{t('guests.named', { name: conversation.guestName })}</span>}
                          {conversation.transport && <span className="shrink-0">{modeName(conversation.transport)} ·</span>}
                          <Folder className="h-2.5 w-2.5 shrink-0" />
                          <span className="truncate">{conversation.cwd ? shortPath(conversation.cwd) : t('live.homeFolder')}</span>
                        </span>
                      </span>
                      <span
                        role="button"
                        title={conversation.status === 'closed' ? t('common.delete') : t('live.stop')}
                        onClick={(event) => {
                          event.stopPropagation()
                          void closeConversation(conversation)
                        }}
                        className="mt-0.5 rounded p-0.5 text-dim opacity-0 hover:text-err group-hover:opacity-100"
                      >
                        <Trash2 className="h-3 w-3" />
                      </span>
                    </Row>
                  )
                })}
                {groupTerminals.map((terminal) => {
                  const program = mainProgramStatus(terminal.programStatus)
                  const editing = renaming === TERMINAL + terminal.id
                  const Row = editing ? 'div' : 'button'
                  return (
                    <Row
                      key={terminal.id}
                      onClick={() => setSelected(TERMINAL + terminal.id)}
                      onContextMenu={(event: MouseEvent) => openMenu(event, TERMINAL + terminal.id)}
                      className={cn(
                        'group mb-0.5 flex w-full items-start gap-2 rounded-md px-2 py-2 text-left',
                        selectedTerminalId === terminal.id ? 'bg-panel2 text-fg' : 'text-muted hover:bg-panel2/50 hover:text-fg',
                      )}
                    >
                      <SquareTerminal className="mt-0.5 h-3.5 w-3.5 shrink-0 text-fg/80" />
                      <span className="min-w-0 flex-1">
                        <span className="flex items-center gap-1.5">
                          {editing
                            ? <RenameInput value={terminalName(terminal)} label={t('live.rename')} onDone={(name) => void renamed(TERMINAL + terminal.id, name)} />
                            : <span className="truncate text-sm" onDoubleClick={() => setRenaming(TERMINAL + terminal.id)}>{terminalName(terminal)}</span>}
                          <span className={cn('h-1.5 w-1.5 shrink-0 rounded-full', terminal.status === 'running' ? 'bg-ok' : 'bg-muted/40')} />
                        </span>
                        <span className="mt-0.5 flex items-center gap-1 truncate text-xs text-muted" title={terminal.cwd || undefined}>
                          <Folder className="h-2.5 w-2.5 shrink-0" />
                          <span className="truncate">{terminal.cwd ? shortPath(terminal.cwd) : t('live.defaultFolder')}</span>
                        </span>
                        {terminal.sessionArchived && (
                          <span className="mt-0.5 flex items-center gap-1 truncate text-xs text-muted">
                            <Archive className="h-2.5 w-2.5 shrink-0" />
                            <span className="truncate">{t('live.archivedSessionTerminal')}</span>
                          </span>
                        )}
                        {program && (
                          <span className="mt-1 flex">
                            <ProgramStatusBadge status={program} compact />
                          </span>
                        )}
                      </span>
                      <span
                        role="button"
                        title={t('live.closeTerminal')}
                        onClick={(event) => {
                          event.stopPropagation()
                          void closeTerminal(terminal)
                        }}
                        className="mt-0.5 rounded p-0.5 text-dim opacity-0 hover:text-err group-hover:opacity-100"
                      >
                        <Trash2 className="h-3 w-3" />
                      </span>
                    </Row>
                  )
                })}
              </div>
            )
          })}
          {endedTerminals.length > 0 && (
            <div className="mb-2">
              <div className="px-2 py-1 text-xs uppercase tracking-wider text-dim">{t('live.recentTerminals')}</div>
              {endedTerminals.map((terminal) => {
                const machine = machines.find((item) => item.id === terminal.machineId)
                return (
                  <button
                    key={terminal.id}
                    onClick={() => setSelected(TERMINAL + terminal.id)}
                    className={cn(
                      'mb-0.5 flex w-full items-start gap-2 rounded-md px-2 py-1.5 text-left',
                      selectedTerminalId === terminal.id ? 'bg-panel2 text-fg' : 'text-dim hover:bg-panel2/50 hover:text-fg',
                    )}
                  >
                    <SquareTerminal className="mt-0.5 h-3.5 w-3.5 shrink-0 opacity-60" />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm">{terminal.name || (terminal.cwd ? shortPath(terminal.cwd) : t('live.defaultFolder'))}</span>
                      <span className="mt-0.5 block truncate text-xs text-dim">
                        {machine?.name ?? terminal.machineId} · {formatDateTime(terminal.lastSeenAt ?? terminal.createdAt)}
                      </span>
                    </span>
                  </button>
                )
              })}
            </div>
          )}
          {filtered.length === 0 && filteredTerminals.length === 0 && endedTerminals.length === 0 && <p className="px-2 py-4 text-sm text-muted">{t('live.none')}</p>}
          {hasMore && (
            <Button
              size="sm"
              variant="ghost"
              className="mt-1 w-full text-sm font-normal"
              disabled={loadingMore}
              onClick={loadMore}
            >
              {loadingMore ? t('common.loading') : t('common.loadMore')}
            </Button>
          )}
        </div>
      </aside>}

      <div className="flex min-w-0 flex-1 flex-col">
      {tabbed && (
        <DirectTabs
          tabs={shownTabs}
          selected={selected}
          onSelect={setSelected}
          onClose={closeTab}
          onMenu={openMenu}
          renaming={renaming}
          onRename={setRenaming}
          onRenamed={(key, name) => void renamed(key, name)}
          others={otherTabs}
          onConversation={newConversation}
          onTerminal={newTerminal}
        />
      )}
      {tabbed && problem && <div className="pt-2">{problem}</div>}
      <section ref={sectionRef} className="@container/section flex min-h-0 min-w-0 flex-1">
        {/* One flat list, so a terminal moves between the halves, or behind another
            view, without being built again: that replays all its output. */}
        <div className={cn(
          'min-w-0 flex-1 flex-col',
          !selectedTerminalId ? 'hidden' : side ? 'hidden min-w-[320px] @[40rem]/section:flex' : 'flex',
        )}>
          {aliveTerminals.map((id) => {
            const top = id === selectedTerminalId
            const shown = top || id === split
            return (
              <div key={id} className={cn('min-h-0 flex-1', !shown && 'hidden', !top && 'order-1 border-t border-line')}>
                <TerminalPanel
                  workspaceId={workspaceId}
                  terminalId={id}
                  hidden={!shown}
                  focused={top}
                  pasteText={top ? pasteText : undefined}
                  fill
                  onTerminal={(terminal) => {
                    opened.current.add(terminal.id)
                    void refetchTerminals()
                    // The new shell takes the ended one's tab.
                    setTabs((open) => withTab(open.map((key) => (key === TERMINAL + id ? TERMINAL + terminal.id : key)), TERMINAL + terminal.id))
                    setSelected(TERMINAL + terminal.id)
                  }}
                  onHide={shown && !top ? () => setSplit(selectedTerminalId, '') : undefined}
                  actions={top && <>
                    {shownFolder && (
                      <Button size="icon" variant="ghost" aria-pressed={side === 'files'} aria-label={t('files.title')} title={t(side === 'files' ? 'files.hide' : 'files.title')}
                        className={side === 'files' ? 'bg-panel2 text-fg' : undefined} onClick={() => setSide(side === 'files' ? '' : 'files')}>
                        <FolderTree className="h-3.5 w-3.5" />
                      </Button>
                    )}
                    <Button size="icon" variant="ghost" aria-pressed={side === 'preview'} aria-label={t('preview.title')} title={t(side === 'preview' ? 'preview.hide' : 'preview.title')}
                      className={side === 'preview' ? 'bg-panel2 text-fg' : undefined} onClick={() => setSide(side === 'preview' ? '' : 'preview')}>
                      <Globe className="h-3.5 w-3.5" />
                    </Button>
                    {openTerminal && <TerminalSplitMenu
                      others={terminals.filter((terminal) => terminal.id !== selectedTerminalId)}
                      splitId={split}
                      describe={(terminal) => ({
                        name: terminalName(terminal),
                        place: `${machines.find((machine) => machine.id === terminal.machineId)?.name ?? terminal.machineId} · ${terminal.cwd ? shortPath(terminal.cwd) : t('live.defaultFolder')}`,
                      })}
                      onNew={() => void splitNew(openTerminal)}
                      onPick={(other) => setSplit(selectedTerminalId, other)}
                    />}
                  </>}
                />
              </div>
            )
          })}
        </div>
        {selectedTerminalId ? null : selectedConversation && !transcriptFresh ? (
          <div className="flex h-full flex-1 items-center justify-center text-sm text-muted">{t('common.loading')}</div>
        ) : selectedConversation ? (
          // Wide enough that its header buttons never slide under the side panel,
          // which covers it where there is no room for both.
          <div className={cn('min-w-[320px] flex-1 overflow-hidden', side && 'hidden @[40rem]/section:block')}>
            <LiveSessionChat
              key={`${selectedConversation.id}-${selectedHostOnline ? selectedConversation.hostId : 'stopped'}`}
              draftKey={selectedConversation.id}
              addText={addText}
              hostId={selectedHostOnline ? selectedConversation.hostId : undefined}
              name={selectedConversation.title}
              runtime={selectedConversation.runtimeId}
              isolated={selectedConversation.isolated}
              initialMessages={transcript?.messages ?? []}
              initialQueue={pendingInput}
              resuming={resuming}
              onResume={(text) => void resumeConversation(selectedConversation, text)}
              pickFiles={conversationMachine && isLocalHost(conversationMachine) ? () => pickFiles(selectedConversation.cwd) : undefined}
              onTurnEnd={() => refreshFolder(qc, 'conversations', selectedConversation.id)}
              headerActions={
                <>
                  {([
                    ['changes', GitCompare, 'directGit.title', 'directGit.hide'],
                    ...(selectedConversation.cwd ? [['files', FolderTree, 'files.title', 'files.hide'] as const] : []),
                    ['preview', Globe, 'preview.title', 'preview.hide'],
                    ['terminal', SquareTerminal, 'live.sideTerminal', 'terminal.hide'],
                  ] as const).map(([kind, Icon, label, hide]) => (
                    <Button key={kind} size="icon" variant="ghost" aria-pressed={side === kind} aria-label={t(label)} title={t(side === kind ? hide : label)}
                      className={side === kind ? 'bg-panel2 text-fg' : undefined} onClick={() => setSide(side === kind ? '' : kind)}>
                      <Icon className="h-3.5 w-3.5" />
                    </Button>
                  ))}
                  {selectedHostOnline && selectedConversation.status !== 'closed' && (
                    <Button size="icon" variant="ghost" aria-label={t('live.stop')} title={t('live.stop')} onClick={() => void stopConversation(selectedConversation)}>
                      <Power className="h-3.5 w-3.5" />
                    </Button>
                  )}
                </>
              }
            />
          </div>
        ) : (
          <div className="flex h-full flex-1 flex-col items-center justify-center gap-2 text-muted">
            <MessageSquare className="h-7 w-7 opacity-30" />
            <p className="text-base">{t('live.selectConversation')}</p>
          </div>
        )}
        {side && (
          <div ref={sideRef} style={sideWidth[side] ? { width: sideWidth[side] } : undefined}
            // A remembered width gives way in a smaller window instead of running off it.
            className={cn('flex min-w-[280px] grow @[40rem]/section:grow-0', !sideWidth[side] && (sideTerminal ? 'w-1/2' : 'w-[55%]'))}>
            <ResizeHandle edge="left" className="hidden @[40rem]/section:block" label={t('live.resizeSide')}
              measure={() => sideRef.current?.getBoundingClientRect().width ?? 0} onResize={resizeSide} />
            <div className="min-w-0 flex-1">
              {side === 'files' ? (
                <FilesPanel key={selected} source={selectedTerminalId ? 'terminal-sessions' : 'conversations'} id={selectedTerminalId || selected}
                  cwd={shownFolder ?? ''} onHide={() => setSide('')} />
              ) : side === 'preview' ? (
                <PreviewPanel key={selected} source={selectedTerminalId ? 'terminal-sessions' : 'conversations'} id={selectedTerminalId || selected} onHide={() => setSide('')}
                  onPick={selectedTerminalId ? pickToTerminal : pickToChat} pickTarget={selectedTerminalId ? 'terminal' : 'chat'} />
              ) : !selectedConversation ? null : sideTerminal ? (
                // The conversation's folder on its machine; a direct terminal in
                // the same place is the same shell.
                <TerminalPanel
                  key={selectedConversation.id}
                  workspaceId={workspaceId}
                  machineId={selectedConversation.machineId}
                  cwd={selectedConversation.cwd ?? ''}
                  fill
                  onTerminal={() => void refetchTerminals()}
                  onHide={() => setSide('')}
                />
              ) : (
                <ChangesPanel key={selectedConversation.id} conversationId={selectedConversation.id} onHide={() => setSide('')} />
              )}
            </div>
          </div>
        )}
      </section>
      </div>

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent
          title={createKind === 'terminal' ? t('live.newTerminalTitle') : t('live.newTitle')}
          description={createKind === 'terminal' ? t('live.newTerminalHint') : t('live.subtitle')}
        >
          <div className="flex flex-col gap-2">
            {eligible.length === 0 ? <p className="text-base text-muted">{t('live.noHost')}</p> : (
              <MachineSelect
                machines={eligible}
                value={machineId}
                onChange={(value) => {
                  setMachineId(value)
                  setRuntimeId(directRuntimes(eligible.find((item) => item.id === value), catalog)[0]?.id ?? '')
                  setCwd('')
                }}
              />
            )}
            {createKind === 'conversation' && (
              <>
                <RuntimeSelect
                  runtimes={runtimeOptions.map((runtime) => ({ id: runtime.id, name: runtime.name, hint: runtime.version }))}
                  machines={machines}
                  value={runtimeId}
                  onChange={setRuntimeId}
                />
                {modes.length > 0 && !isolate && (
                  <div className="space-y-1.5">
                    {modes.length > 1 && (
                      <>
                        <p className="text-sm text-muted">{t('live.startIn')}</p>
                        <Segmented fill label={t('live.startIn')} value={mode} onChange={setRequestedMode}
                          options={modes.map((item) => ({ value: item, label: modeName(item) }))} />
                      </>
                    )}
                    <p className="text-sm text-muted">
                      {t(MODE_HINTS[mode], { name: selectedRuntime?.name ?? runtimeId })}
                      {mode === 'acp' && ` ${t(selectedRuntime?.loadSession == null
                        ? 'live.resumeUnknown' : selectedRuntime.loadSession ? 'live.resumable' : 'live.notResumable')}`}
                    </p>
                  </div>
                )}
                <Input value={title} onChange={(event) => setTitle(event.target.value)} placeholder={t('live.hostName')} />
              </>
            )}
            <Button
              className="w-full justify-start bg-panel px-2 text-left text-sm font-normal"
              type="button"
              disabled={!selectedMachine}
              onClick={() => void chooseFolder()}
            >
              <span className="truncate">{cwd || t('live.chooseFolder')}</span>
            </Button>
            {createKind === 'conversation' && mode !== 'terminal' && selectedRuntime?.canIsolate !== undefined && (
              <label className="flex items-start gap-2 text-sm text-fg">
                <Checkbox className="mt-0.5" checked={isolate} disabled={creating || !selectedRuntime.canIsolate} onChange={setIsolated} />
                <span>
                  <span className="flex items-center gap-2">{t('live.isolate')} <Experimental /></span>
                  <span className="mt-1 block text-muted">{selectedRuntime.canIsolate ? t('live.isolateHint') : selectedRuntime.isolationError}</span>
                </span>
              </label>
            )}
            {createKind === 'conversation' && mode !== 'terminal' && !isolate && (
              <label className="flex items-start gap-2 text-sm text-fg">
                <Checkbox className="mt-0.5" checked={worktree} disabled={creating} onChange={setWorktree} />
                <span>{t('live.worktree')}<span className="mt-1 block text-muted">{t('live.worktreeHint')}</span></span>
              </label>
            )}
            {actionError && !folderOpen && <p className="break-words text-xs text-err">{actionError}</p>}
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={() => setCreateOpen(false)}>
                {t('common.cancel')}
              </Button>
              {createKind === 'terminal' ? (
                <Button type="button" variant="primary" disabled={creating || !selectedMachine} onClick={() => void createTerminal()}>
                  {creating ? t('live.starting') : t('live.start')}
                </Button>
              ) : (
                <Button type="button" variant="primary" disabled={creating || loadingCatalog || !selectedMachine || !selectedRuntime} onClick={() => void create()}>
                  {creating ? t('live.starting') : t('live.start')}
                </Button>
              )}
            </div>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={folderOpen} onOpenChange={setFolderOpen}>
        <DialogContent title={t('live.chooseFolder')} description={folder?.path || t('live.selectFolder')}>
          <div className="flex max-h-[380px] flex-col gap-1 overflow-y-auto">
            {folder?.parent && (
              <Button
                size="sm"
                variant="ghost"
                className="shrink-0 justify-start px-2 text-sm font-normal"
                type="button"
                onClick={() => void openFolder(folder.parent)}
              >
                .. {t('live.parentFolder')}
              </Button>
            )}
            {(!folder || folder.path === '') &&
              (folder?.roots ?? []).map((entry) => (
                <Button
                  size="sm"
                  variant="ghost"
                  className="shrink-0 justify-start px-2 text-sm font-normal text-fg"
                  key={entry.path}
                  type="button"
                  onClick={() => void openFolder(entry.path)}
                >
                  {entry.name} · {entry.path}
                </Button>
              ))}
            {folderLoading && <p className="px-2 py-2 text-xs text-muted">{t('common.loading')}</p>}
            {!folderLoading && actionError && (
              <div className="flex flex-col items-start gap-1.5 px-2 py-2">
                <p className="break-words text-xs text-err">{actionError}</p>
                {isDesktopRuntime() && actionError.includes('Privacy & Security') && selectedMachine && isLocalHost(selectedMachine) && (
                  <Button type="button" size="sm" onClick={() => void desktopApi.openPrivacySettings().catch((error) => setActionError(errorMessage(error)))}>
                    {t('live.openPrivacySettings')}
                  </Button>
                )}
              </div>
            )}
            {!folderLoading &&
              folder?.entries.map((entry) => (
                <Button
                  size="sm"
                  variant="ghost"
                  className="shrink-0 justify-between px-2 text-sm font-normal text-fg"
                  key={entry.path}
                  type="button"
                  onClick={() => void openFolder(entry.path)}
                >
                  <span>{entry.name}</span>
                  <span className="text-xs text-muted">{t('live.openFolder')}</span>
                </Button>
              ))}
          </div>
          <div className="mt-2 flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={() => setFolderOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              type="button"
              variant="primary"
              disabled={folderLoading || !selectedMachine || !folder?.path}
              onClick={() => {
                if (!folder?.path) return
                setCwd(folder.path)
                setFolderOpen(false)
              }}
            >
              {t('live.useFolder')}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  )
}

/** Keeps the last two folders of a path, which tell conversations apart. */
function shortPath(path: string) {
  const parts = path.split(/[\\/]/).filter(Boolean)
  return parts.length <= 2 ? path : `…/${parts.slice(-2).join('/')}`
}
