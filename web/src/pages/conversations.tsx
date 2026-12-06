import { useEffect, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Folder, MessageSquare, Plus, Search, Trash2 } from 'lucide-react'
import { api, type Conversation, type DirectoryListing } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { Dialog, DialogContent } from '../components/ui/dialog'
import { LiveSessionChat } from '../components/live-session-chat'
import { AgentIcon, registryIdsByBackend } from '../components/agent-icon'
import { MachineSelect, OsIcon, RuntimeSelect, StatusDot } from '../components/host-select'
import { errorMessage } from '../lib/errors'
import { desktopApi } from '../lib/desktop'
import { isLocalHost } from '../lib/hosts'
import { isDesktopRuntime } from '../components/app-topbar'
import { usePagedList } from '../lib/use-paged'

export default function ConversationsPage() {
  const { t } = useI18n()
  const { workspaceId } = useWorkspace()
  const [selected, setSelected] = useState('')
  const [query, setQuery] = useState('')
  const [machineFilter, setMachineFilter] = useState('all')
  const [createOpen, setCreateOpen] = useState(false)
  const [machineId, setMachineId] = useState('')
  const [runtimeId, setRuntimeId] = useState('')
  const [title, setTitle] = useState('')
  const [cwd, setCwd] = useState('')
  const [folderOpen, setFolderOpen] = useState(false)
  const [folder, setFolder] = useState<DirectoryListing | null>(null)
  const [folderLoading, setFolderLoading] = useState(false)
  const [creating, setCreating] = useState(false)
  // Shown inline: the desktop webview does not implement window.alert.
  const [actionError, setActionError] = useState('')

  const { data: machinesData } = useQuery({ queryKey: ['machines'], queryFn: api.machines })
  const machines = machinesData?.items ?? []
  const { data: runtimeCatalog } = useQuery({ queryKey: ['runtimes'], queryFn: api.runtimes })
  const registryIds = registryIdsByBackend(runtimeCatalog?.items ?? [], machines)
  const {
    items: conversations,
    refetch,
    hasMore,
    loadingMore,
    loadMore,
  } = usePagedList(['conversations', workspaceId], (cursor) => api.conversations(workspaceId, cursor), {
    refetchInterval: 5000,
  })
  const selectedConversation = conversations.find((conversation) => conversation.id === selected)
  const selectedMachine = machines.find((machine) => machine.id === machineId)
  const runtimeOptions = (selectedMachine?.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
  const selectedRuntime = selectedMachine?.runtimeDetails?.find((runtime) => runtime.id === runtimeId)

  const { data: liveData, refetch: refetchHosts } = useQuery({
    queryKey: ['live-hosts'],
    queryFn: api.liveHosts,
    refetchInterval: 5000,
  })
  const liveHosts = liveData?.items ?? []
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
    if (machines.length === 0) return
    const readyRuntimes = (machine?: (typeof machines)[number]) =>
      (machine?.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
    const hasReady = (machine?: (typeof machines)[number]) => readyRuntimes(machine).length > 0
    const chooseRuntime = (machine?: (typeof machines)[number]) => readyRuntimes(machine)[0]?.id ?? ''
    const current = machines.find((machine) => machine.id === machineId)
    if (!current || !hasReady(current)) {
      const first = machines.find((machine) => hasReady(machine)) ?? machines[0]
      setMachineId(first.id)
      setRuntimeId(chooseRuntime(first))
      return
    }
    if (!runtimeId || !current.runtimeDetails?.some((runtime) => runtime.id === runtimeId && runtime.status === 'ready')) {
      setRuntimeId(chooseRuntime(current))
    }
  }, [machines, machineId, runtimeId])

  useEffect(() => {
    if (!selected && conversations.length > 0) setSelected(conversations[0].id)
    if (selected && !conversations.some((conversation) => conversation.id === selected)) setSelected('')
  }, [conversations, selected])

  const filtered = useMemo(() => {
    const text = query.trim().toLowerCase()
    return conversations.filter((conversation) => {
      if (machineFilter !== 'all' && conversation.machineId !== machineFilter) return false
      if (!text) return true
      return `${conversation.title} ${conversation.runtimeId} ${conversation.cwd ?? ''}`.toLowerCase().includes(text)
    })
  }, [conversations, query, machineFilter])

  const groups = useMemo(() => {
    const map = new Map<string, Conversation[]>()
    for (const conversation of filtered) {
      const key = conversation.machineId || '-'
      map.set(key, [...(map.get(key) ?? []), conversation])
    }
    return [...map.entries()]
  }, [filtered])

  const create = async () => {
    if (!machineId || !runtimeId) return
    setCreating(true)
    setActionError('')
    try {
      const created = await api.openConversation({
        workspaceId,
        machineId,
        runtimeId,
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
      if (selected === conversation.id) setSelected('')
      void refetch()
    } catch (error) {
      setActionError(errorMessage(error))
    }
  }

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
      setActionError('')
      try {
        const picked = await desktopApi.pickDirectory({ title: t('live.chooseFolder'), current: cwd })
        if (picked.path) setCwd(picked.path)
      } catch (error) {
        setActionError(errorMessage(error))
      }
      return
    }
    void openFolder(cwd)
  }

  const openFolder = async (path: string) => {
    setFolderOpen(true)
    setFolderLoading(true)
    setActionError('')
    try {
      setFolder(await api.directories(path, machineId))
    } catch (error) {
      setActionError(errorMessage(error))
    } finally {
      setFolderLoading(false)
    }
  }

  return (
    <div className="flex h-full min-h-0">
      <aside className="flex w-[300px] shrink-0 flex-col border-r border-line">
        <div className="flex items-start justify-between gap-2 px-4 pb-2 pt-4">
          <div>
            <h1 className="text-[16px] font-semibold tracking-tight">{t('live.conversationsTitle')}</h1>
            <p className="mt-0.5 text-[11px] text-muted">{hasMore ? `${conversations.length}+` : conversations.length} conversations</p>
          </div>
          <Button variant="primary" className="h-7" onClick={() => { setActionError(''); setCreateOpen(true) }}>
            <Plus className="h-3.5 w-3.5" /> {t('live.start')}
          </Button>
        </div>
        <div className="relative px-3 pb-2">
          <Search className="pointer-events-none absolute left-5 top-2 h-3.5 w-3.5 text-muted" />
          <Input className="pl-8" value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('live.searchConversations')} />
        </div>
        {actionError && !createOpen && !folderOpen && (
          <p className="mx-3 mb-2 flex items-start gap-1 rounded border border-err/40 bg-err/10 px-2 py-1 text-[11px] text-err">
            <span className="min-w-0 flex-1 break-words">{actionError}</span>
            <button type="button" onClick={() => setActionError('')} className="shrink-0 hover:text-fg">×</button>
          </p>
        )}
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
          {groups.map(([groupMachineId, items]) => {
            const machine = machines.find((item) => item.id === groupMachineId)
            return (
              <div key={groupMachineId} className="mb-2">
                <div className="flex items-center gap-1.5 px-2 py-1 text-[10px] uppercase tracking-wider text-muted/70">
                  <OsIcon labels={machine?.labels} className="h-3 w-3" />
                  <span className="truncate">{machine?.name ?? groupMachineId}</span>
                  <StatusDot online={machine?.status === 'online'} />
                </div>
                {items.map((conversation) => {
                  const runtime = machine?.runtimeDetails?.find((item) => item.id === conversation.runtimeId)
                  const online = Boolean(conversation.hostId && liveHosts.some((host) => host.id === conversation.hostId))
                  return (
                    <button
                      key={conversation.id}
                      onClick={() => setSelected(conversation.id)}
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
                          <span className="truncate text-[12px]">{conversation.title}</span>
                          <span
                            title={online ? t('live.online') : conversation.status === 'closed' ? t('live.closed') : t('live.offlineStatus')}
                            className={cn('h-1.5 w-1.5 shrink-0 rounded-full', online ? 'bg-ok' : 'bg-muted/40')}
                          />
                        </span>
                        <span className="mt-0.5 flex items-center gap-1 truncate text-[10px] text-muted" title={conversation.cwd || undefined}>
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
                        className="mt-0.5 rounded p-0.5 text-muted/60 opacity-0 hover:text-err group-hover:opacity-100"
                      >
                        <Trash2 className="h-3 w-3" />
                      </span>
                    </button>
                  )
                })}
              </div>
            )
          })}
          {filtered.length === 0 && <p className="px-2 py-4 text-[12px] text-muted">{t('live.none')}</p>}
          {hasMore && (
            <button
              className="mt-1 w-full rounded-md px-2 py-1.5 text-[11.5px] text-muted hover:bg-panel2 hover:text-fg disabled:opacity-40"
              disabled={loadingMore}
              onClick={loadMore}
            >
              {loadingMore ? t('common.loading') : t('common.loadMore')}
            </button>
          )}
        </div>
      </aside>

      <section className="min-w-0 flex-1">
        {selectedConversation && !transcriptFresh ? (
          <div className="flex h-full items-center justify-center text-[12px] text-muted">{t('common.loading')}</div>
        ) : selectedConversation ? (
          <LiveSessionChat
            key={`${selectedConversation.id}-${selectedHostOnline ? selectedConversation.hostId : 'stopped'}`}
            hostId={selectedHostOnline ? selectedConversation.hostId : undefined}
            name={selectedConversation.title}
            runtime={selectedConversation.runtimeId}
            initialMessages={transcript?.messages ?? []}
            initialQueue={pendingInput}
            resuming={resuming}
            onResume={(text) => void resumeConversation(selectedConversation, text)}
            pickFiles={conversationMachine && isLocalHost(conversationMachine) ? () => pickFiles(selectedConversation.cwd) : undefined}
          />
        ) : (
          <div className="flex h-full flex-col items-center justify-center gap-2 text-muted">
            <MessageSquare className="h-7 w-7 opacity-30" />
            <p className="text-[13px]">{t('live.selectConversation')}</p>
          </div>
        )}
      </section>

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent title={t('live.newTitle')} description={t('live.subtitle')}>
          <div className="flex flex-col gap-2">
            <MachineSelect
              machines={machines}
              value={machineId}
              onChange={(value) => {
                const next = machines.find((machine) => machine.id === value)
                setMachineId(value)
                const options = (next?.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
                setRuntimeId(options[0]?.id ?? '')
                // A folder belongs to one machine.
                setCwd('')
              }}
            />
            <RuntimeSelect
              runtimes={runtimeOptions.map((runtime) => ({ id: runtime.id, name: runtime.name, hint: runtime.version }))}
              machines={machines}
              value={runtimeId}
              onChange={setRuntimeId}
            />
            <Input value={title} onChange={(event) => setTitle(event.target.value)} placeholder={t('live.hostName')} />
            <button
              type="button"
              onClick={() => void chooseFolder()}
              className="rounded-md border border-line2 bg-panel px-2 py-1.5 text-left text-[12px] text-fg"
            >
              {cwd || t('live.chooseFolder')}
            </button>
            {actionError && !folderOpen && <p className="break-words text-[11px] text-err">{actionError}</p>}
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={() => setCreateOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button type="button" variant="primary" disabled={creating || !machineId || !runtimeId} onClick={() => void create()}>
                {creating ? t('live.starting') : t('live.start')}
              </Button>
            </div>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog open={folderOpen} onOpenChange={setFolderOpen}>
        <DialogContent title={t('live.chooseFolder')} description={folder?.path || t('live.selectFolder')}>
          <div className="flex max-h-[380px] flex-col gap-1 overflow-y-auto">
            {folder?.parent && (
              <button
                type="button"
                onClick={() => void openFolder(folder.parent)}
                className="rounded px-2 py-1.5 text-left text-[12px] text-muted hover:bg-panel2"
              >
                .. {t('live.parentFolder')}
              </button>
            )}
            {(!folder || folder.path === '') &&
              (folder?.roots ?? []).map((entry) => (
                <button
                  key={entry.path}
                  type="button"
                  onClick={() => void openFolder(entry.path)}
                  className="rounded px-2 py-1.5 text-left text-[12px] hover:bg-panel2"
                >
                  {entry.name} · {entry.path}
                </button>
              ))}
            {folderLoading && <p className="px-2 py-2 text-[11px] text-muted">{t('common.loading')}</p>}
            {!folderLoading && actionError && (
              <div className="flex flex-col items-start gap-1.5 px-2 py-2">
                <p className="break-words text-[11px] text-err">{actionError}</p>
                {isDesktopRuntime() && actionError.includes('Privacy & Security') && selectedMachine && isLocalHost(selectedMachine) && (
                  <Button type="button" size="sm" onClick={() => void desktopApi.openPrivacySettings().catch((error) => setActionError(errorMessage(error)))}>
                    {t('live.openPrivacySettings')}
                  </Button>
                )}
              </div>
            )}
            {!folderLoading &&
              folder?.entries.map((entry) => (
                <button
                  key={entry.path}
                  type="button"
                  onClick={() => void openFolder(entry.path)}
                  className="flex items-center justify-between rounded px-2 py-1.5 text-left text-[12px] hover:bg-panel2"
                >
                  <span>{entry.name}</span>
                  <span className="text-[10px] text-muted">{t('live.openFolder')}</span>
                </button>
              ))}
          </div>
          <div className="mt-2 flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={() => setFolderOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              type="button"
              variant="primary"
              disabled={!folder?.path}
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
