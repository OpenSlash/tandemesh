import { useEffect, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { MessageSquare, Monitor, Plus, Radio, Search, Trash2 } from 'lucide-react'
import { api, type Agent, type Conversation, type DirectoryListing } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { Dialog, DialogContent } from '../components/ui/dialog'
import { LiveSessionChat } from '../components/live-session-chat'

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

  const { data: agentsData } = useQuery({ queryKey: ['agents', workspaceId], queryFn: () => api.agents(workspaceId) })
  const agents = agentsData?.items ?? []
  const { data: machinesData } = useQuery({ queryKey: ['machines'], queryFn: api.machines })
  const machines = machinesData?.items ?? []
  const { data: conversationData, refetch } = useQuery({
    queryKey: ['conversations', workspaceId],
    queryFn: () => api.conversations(workspaceId),
    refetchInterval: 5000,
  })
  const conversations = conversationData?.items ?? []
  const selectedConversation = conversations.find((conversation) => conversation.id === selected)
  const selectedMachine = machines.find((machine) => machine.id === machineId)
  const runtimeOptions = (selectedMachine?.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
  const selectedRuntime = selectedMachine?.runtimeDetails?.find((runtime) => runtime.id === runtimeId)
  const selectedAgent = agents.find((agent) => agent.backend === runtimeId && (!agent.machineId || agent.machineId === machineId))

  const { data: liveData, refetch: refetchHosts } = useQuery({
    queryKey: ['live-hosts'],
    queryFn: api.liveHosts,
    refetchInterval: 5000,
  })
  const liveHosts = liveData?.items ?? []
  const selectedHostOnline = Boolean(
    selectedConversation?.hostId && liveHosts.some((host) => host.id === selectedConversation.hostId),
  )
  const { data: transcript } = useQuery({
    queryKey: ['conversation', selected],
    queryFn: () => api.conversation(selected),
    enabled: Boolean(selectedConversation?.hostId),
  })

  useEffect(() => {
    if (machines.length === 0) return
    const readyRuntimes = (machine?: (typeof machines)[number]) =>
      (machine?.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
    const hasReady = (machine?: (typeof machines)[number]) => readyRuntimes(machine).length > 0
    const chooseRuntime = (machine?: (typeof machines)[number]) => {
      const options = readyRuntimes(machine)
      const preferred = options.find((runtime) =>
        agents.some((agent) => agent.backend === runtime.id && (!agent.machineId || agent.machineId === machine?.id)),
      )
      return (preferred ?? options[0])?.id ?? ''
    }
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
  }, [machines, agents, machineId, runtimeId])

  useEffect(() => {
    if (!selected && conversations.length > 0) setSelected(conversations[0].id)
    if (selected && !conversations.some((conversation) => conversation.id === selected)) setSelected('')
  }, [conversations, selected])

  const filtered = useMemo(() => {
    const text = query.trim().toLowerCase()
    return conversations.filter((conversation) => {
      if (machineFilter !== 'all' && conversation.machineId !== machineFilter) return false
      if (!text) return true
      const agent = agents.find((item) => item.id === conversation.agentId)
      return `${conversation.title} ${conversation.runtimeId} ${agent?.name ?? ''}`.toLowerCase().includes(text)
    })
  }, [conversations, agents, query, machineFilter])

  const groups = useMemo(() => {
    const map = new Map<string, Conversation[]>()
    for (const conversation of filtered) {
      const key = `${conversation.machineId || '-'}::${conversation.runtimeId || '-'}`
      map.set(key, [...(map.get(key) ?? []), conversation])
    }
    return [...map.entries()]
  }, [filtered])

  const create = async () => {
    if (!selectedAgent || !machineId || !runtimeId) return
    setCreating(true)
    try {
      const created = await api.createConversation(selectedAgent.id, {
        workspaceId: selectedAgent.workspaceId,
        machineId,
        runtimeId,
        provider: runtimeId,
        title: title.trim() || `${selectedRuntime?.name ?? runtimeId} chat`,
        cwd: cwd.trim(),
      })
      setCreateOpen(false)
      setTitle('')
      setSelected(created.id)
      window.setTimeout(() => void refetch(), 2000)
    } catch (error) {
      window.alert(error instanceof Error ? error.message : String(error))
    } finally {
      setCreating(false)
    }
  }

  const closeConversation = async (conversation: Conversation) => {
    try {
      await api.closeConversation(conversation.id)
      if (selected === conversation.id) setSelected('')
      void refetch()
    } catch (error) {
      window.alert(error instanceof Error ? error.message : String(error))
    }
  }

  const resumeConversation = async (conversation: Conversation) => {
    try {
      const resumed = await api.resumeConversation(conversation.id)
      setSelected(resumed.id)
      void refetch()
      window.setTimeout(() => void refetchHosts(), 2500)
    } catch (error) {
      window.alert(error instanceof Error ? error.message : String(error))
    }
  }

  const openFolder = async (path: string) => {
    setFolderOpen(true)
    setFolderLoading(true)
    try {
      setFolder(await api.directories(path))
    } catch (error) {
      window.alert(error instanceof Error ? error.message : String(error))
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
            <p className="mt-0.5 text-[11px] text-muted">{conversations.length} conversations</p>
          </div>
          <Button variant="primary" className="h-7" onClick={() => setCreateOpen(true)}>
            <Plus className="h-3.5 w-3.5" /> {t('live.start')}
          </Button>
        </div>
        <div className="relative px-3 pb-2">
          <Search className="pointer-events-none absolute left-5 top-2 h-3.5 w-3.5 text-muted" />
          <Input className="pl-8" value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('live.searchConversations')} />
        </div>
        <div className="px-3 pb-2">
          <select
            value={machineFilter}
            onChange={(event) => setMachineFilter(event.target.value)}
            className="w-full rounded-md border border-line2 bg-panel px-2 py-1.5 text-[11px] text-fg"
          >
            <option value="all">{t('live.allHosts')}</option>
            {machines.map((machine) => (
              <option key={machine.id} value={machine.id}>
                {machine.name}
              </option>
            ))}
          </select>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
          {groups.map(([key, items]) => {
            const [groupMachineId, groupRuntimeId] = key.split('::')
            const machine = machines.find((item) => item.id === groupMachineId)
            const runtime = machine?.runtimeDetails?.find((item) => item.id === groupRuntimeId)
            return (
              <div key={key} className="mb-2">
                <div className="flex items-center gap-1.5 px-2 py-1 text-[10px] uppercase tracking-wider text-muted/70">
                  <Monitor className="h-3 w-3" /> {machine?.name ?? groupMachineId} · {runtime?.name ?? groupRuntimeId}
                </div>
                {items.map((conversation) => {
                  const agent = agents.find((item) => item.id === conversation.agentId)
                  return (
                    <button
                      key={conversation.id}
                      onClick={() => setSelected(conversation.id)}
                      className={cn(
                        'mb-0.5 flex w-full items-start gap-2 rounded-md px-2 py-2 text-left',
                        selected === conversation.id ? 'bg-panel2 text-fg' : 'text-muted hover:bg-panel2/50 hover:text-fg',
                      )}
                    >
                      <Radio className="mt-0.5 h-3 w-3 shrink-0" />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-[12px]">{conversation.title}</span>
                        <span className="block truncate text-[10px] text-muted">
                          {agent?.name ?? conversation.agentId} · {conversation.status}
                        </span>
                      </span>
                      <span
                        role="button"
                        title={t('live.stop')}
                        onClick={(event) => {
                          event.stopPropagation()
                          void closeConversation(conversation)
                        }}
                        className="mt-0.5 rounded p-0.5 text-muted/60 hover:text-err"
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
        </div>
      </aside>

      <section className="min-w-0 flex-1">
        {selectedConversation && selectedHostOnline ? (
          <LiveSessionChat
            key={`${selectedConversation.id}-${selectedConversation.hostId}`}
            hostId={selectedConversation.hostId!}
            name={selectedConversation.title}
            runtime={selectedConversation.runtimeId}
            initialMessages={transcript?.messages ?? []}
          />
        ) : selectedConversation ? (
          <div className="flex h-full flex-col items-center justify-center gap-2 text-muted">
            <MessageSquare className="h-7 w-7 opacity-30" />
            <p className="text-[13px]">{t('live.disconnected')}</p>
            {selectedConversation.backendSessionId ? (
              <Button variant="primary" onClick={() => void resumeConversation(selectedConversation)}>
                {t('live.resume')}
              </Button>
            ) : (
              <p className="max-w-sm text-center text-[11px] text-muted/70">{t('live.noBackendSession')}</p>
            )}
          </div>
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
            <select
              value={machineId}
              onChange={(event) => {
                const next = machines.find((machine) => machine.id === event.target.value)
                setMachineId(event.target.value)
                const options = (next?.runtimeDetails ?? []).filter((runtime) => runtime.status === 'ready')
                const preferred = options.find((runtime) =>
                  agents.some((agent) => agent.backend === runtime.id && (!agent.machineId || agent.machineId === next?.id)),
                )
                setRuntimeId((preferred ?? options[0])?.id ?? '')
              }}
              className="rounded-md border border-line2 bg-panel px-2 py-1.5 text-[12px] text-fg"
            >
              {machines.map((machine) => (
                <option key={machine.id} value={machine.id}>
                  {machine.name} · {machine.status}
                </option>
              ))}
            </select>
            <select
              value={runtimeId}
              onChange={(event) => setRuntimeId(event.target.value)}
              className="rounded-md border border-line2 bg-panel px-2 py-1.5 text-[12px] text-fg"
            >
              {runtimeOptions.map((runtime) => (
                <option key={runtime.id} value={runtime.id}>
                  {runtime.name} · {runtime.version ?? runtime.id}
                </option>
              ))}
            </select>
            {!selectedAgent && runtimeId && <p className="text-[11px] text-warn">{t('live.noRuntimeAgent')}</p>}
            <Input value={title} onChange={(event) => setTitle(event.target.value)} placeholder={t('live.hostName')} />
            <button
              type="button"
              onClick={() => void openFolder(cwd)}
              className="rounded-md border border-line2 bg-panel px-2 py-1.5 text-left text-[12px] text-fg"
            >
              {cwd || t('live.chooseFolder')}
            </button>
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={() => setCreateOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button type="button" variant="primary" disabled={creating || !selectedAgent} onClick={() => void create()}>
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
