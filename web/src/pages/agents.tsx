import { useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Bot, Plus, Trash2, AlertTriangle } from 'lucide-react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { api, type Agent, type Machine } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { Dialog, DialogContent, DialogTrigger } from '../components/ui/dialog'
import { AgentIcon, registryIdsByBackend, runtimeNamesById } from '../components/agent-icon'
import { OsIcon, StatusDot } from '../components/host-select'
import { AgentTabs } from '../components/agent-tabs'
import { isLocalHost } from '../lib/hosts'
import { readyBackends, runtimeReady } from '../lib/runtimes'
import { Picker, Select } from '../components/ui/select'
import { confirmAction } from '../components/ui/ask'
import { Checkbox } from '../components/ui/checkbox'
import { Textarea } from '../components/ui/textarea'
import { isComposing } from '../lib/utils'

const MODEL_OPTIONS: Record<string, string[]> = {
  claude: ['claude-sonnet-4-5', 'claude-opus-4-1', 'claude-haiku-4-5'],
  codex: ['gpt-5-codex', 'gpt-5', 'o4-mini'],
  opencode: ['claude-sonnet-4-5', 'gpt-5', 'qwen3-coder'],
  deepseek: ['deepseek-chat', 'deepseek-reasoner'],
  gemini: ['gemini-2.5-pro', 'gemini-2.5-flash'],
  cursor: ['auto', 'claude-sonnet-4-5', 'gpt-5'],
  qwen: ['qwen3-coder-plus', 'qwen3-coder-flash'],
}
export default function AgentsPage() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const { workspaceId, workspaces } = useWorkspace()
  const [searchParams] = useSearchParams()
  const scope = searchParams.get('scope') === 'all' ? 'all' : workspaceId
  const { data, isLoading, error } = useQuery({
    queryKey: ['agents', scope],
    queryFn: () => api.agents(scope),
  })
  const items = data?.items ?? []
  const { data: machinesData } = useQuery({
    queryKey: ['machines'],
    queryFn: api.machines,
    refetchInterval: 15000,
  })
  const machines = machinesData?.items ?? []
  const { data: runtimeCatalog } = useQuery({ queryKey: ['runtimes'], queryFn: api.runtimes })
  const registryIds = registryIdsByBackend(runtimeCatalog?.items ?? [], machines)
  const nameOf = runtimeNamesById(runtimeCatalog?.items ?? [], machines)
  const available = new Set(
    machines.flatMap((machine) => [...machine.agents, ...Object.keys(machine.runtimes ?? {})]),
  )
  const missing = [...new Set(items.map((agent) => agent.backend))].filter((b) => !available.has(b))

  const [editWorkspaceIds, setEditWorkspaceIds] = useState<string[]>([])
  const [editFor, setEditFor] = useState<Agent | null>(null)
  const [editSessionMode, setEditSessionMode] = useState<'off' | 'task' | 'agent'>('off')
  const [editName, setEditName] = useState('')
  const [editInstructions, setEditInstructions] = useState('')
  const [editEnv, setEditEnv] = useState('')
  const [editBackend, setEditBackend] = useState('claude')
  const [editMachineId, setEditMachineId] = useState('')
  const [editModel, setEditModel] = useState('')
  const [editCustomModel, setEditCustomModel] = useState('')
  const [editAskTools, setEditAskTools] = useState<string[]>([])

  const update = useMutation({
    mutationFn: async () => {
      if (!editFor) throw new Error('no agent')
      await api.updateAgent(editFor.id, {
        name: editName,
        instructions: editInstructions,
        backend: editBackend,
        model: editModel === '__custom' ? editCustomModel : editModel,
        machineId: editMachineId,
        tools: { ...(editFor.tools ?? {}), approval: { ...((editFor.tools?.approval as Record<string, unknown>) ?? {}), ask: editAskTools } },
        sessionMode: editSessionMode,
        workspaceId: editWorkspaceIds[0] ?? editFor.workspaceId,
        workspaceIds: editWorkspaceIds,
      })
      const vars: Record<string, string> = {}
      editEnv.split('\n').forEach((line) => {
        const i = line.indexOf('=')
        if (i > 0) vars[line.slice(0, i).trim()] = line.slice(i + 1)
      })
      if (Object.keys(vars).length > 0) await api.putAgentEnv(editFor.id, vars)
    },
    onSuccess: () => {
      setEditFor(null)
      qc.invalidateQueries({ queryKey: ['agents'] })
    },
  })
  const remove = useMutation({
    mutationFn: (id: string) => api.deleteAgent(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['agents'] }),
  })

  return (
    <div className="px-6 py-5">
      <AgentTabs all={scope === 'all'} />
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-[18px] font-semibold tracking-tight">{t('page.agents')}</h1>
          <p className="mt-0.5 text-[12px] text-muted">{t('agents.subtitle')}</p>
        </div>
        <NewAgentDialog
          trigger={
            <Button variant="primary">
              <Plus className="h-3.5 w-3.5" /> {t('agents.new')}
            </Button>
          }
        />
      </div>

      {machines.length === 0 && (
        <div className="mt-3 flex items-start gap-2 rounded-md border border-warn/30 bg-warn/10 px-3 py-2 text-[11.5px] text-warn">
          <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          {t('agents.noMachine')}
        </div>
      )}
      {machines.length > 0 && missing.length > 0 && (
        <div className="mt-3 flex items-start gap-2 rounded-md border border-warn/30 bg-warn/10 px-3 py-2 text-[11.5px] text-warn">
          <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          {t('agents.missingRuntime', { backends: missing.map(nameOf).join(', ') })}
        </div>
      )}

      {error && <p className="mt-4 text-[12px] text-err">{String(error.message)}</p>}
      {isLoading && <p className="mt-6 text-[12px] text-muted">{t('common.loading')}</p>}

      <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
        {items.map((a) => (
          <div key={a.id} onClick={() => navigate(`/agents/${a.id}`)} className="cursor-pointer rounded-lg border border-line bg-panel/40 p-3 hover:border-line2">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2">
                <Bot className="h-3.5 w-3.5 text-accent2" />
                <span className="text-[13px] font-medium">{a.name}</span>
              </div>
              <div className="flex items-center gap-2">
                <button
                  className="text-[10px] text-muted hover:text-fg"
                  onClick={(event) => {
                    event.stopPropagation()
                    setEditFor(a)
                    setEditSessionMode((a.sessionMode as 'off' | 'task' | 'agent') ?? 'off')
                    setEditName(a.name)
                    setEditWorkspaceIds(a.workspaceIds?.length ? a.workspaceIds : [a.workspaceId])
                    setEditInstructions(a.instructions ?? '')
                    setEditEnv('')
                    setEditBackend(a.backend)
                    setEditMachineId(a.machineId ?? '')
                    setEditModel(
                      a.model && MODEL_OPTIONS[a.backend]?.includes(a.model) ? a.model : a.model ? '__custom' : '',
                    )
                    setEditCustomModel(
                      a.model && MODEL_OPTIONS[a.backend]?.includes(a.model) ? '' : a.model ?? '',
                    )
                    setEditAskTools(((a.tools?.approval as { ask?: string[] } | undefined)?.ask) ?? [])
                    api.agentEnv(a.id).then((r) => setEditEnv(r.keys.map((k) => k + '=').join('\\n'))).catch(() => {})
                  }}
                >
                  {t('common.edit')}
                </button>
                <button
                  className="text-muted hover:text-err"
                  onClick={(event) => {
                    event.stopPropagation()
                    remove.mutate(a.id)
                  }}
                  title={t('common.delete')}
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
            {a.machineId && (
              <p className="mt-1 text-[10.5px] text-muted">
                {t('agents.machine')}:{' '}
                {machines.find((machine) => machine.id === a.machineId)?.name ?? a.machineId}
              </p>
            )}
            <p className="mt-1 text-[10.5px] text-muted">
              {t('agents.workspaces')}:{' '}
              {(a.workspaceIds?.length ? a.workspaceIds : [a.workspaceId])
                .map((id) => workspaces.find((workspace) => workspace.id === id)?.name ?? id)
                .join(', ')}
            </p>
            <div className="mt-2 flex flex-wrap gap-1 text-[10px]">
              <span className="inline-flex items-center gap-1 rounded border border-line2 px-1.5 py-0.5 text-muted">
                <AgentIcon registryId={registryIds.get(a.backend)} name={a.backend} className="h-3 w-3" />
                {nameOf(a.backend)}
                {a.model ? ` · ${a.model}` : ''}
              </span>
            </div>
          </div>
        ))}
      </div>
      {!isLoading && items.length === 0 && (
        <p className="mt-8 text-[12px] text-muted">{t('agents.empty')}</p>
      )}

      <Dialog open={!!editFor} onOpenChange={(open) => !open && setEditFor(null)}>
        <DialogContent title={editFor?.name ?? ''} description={t('agents.editHint')}>
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault()
              update.mutate()
            }}
          >
            <label className="text-[12px] text-muted">
              {t('common.name')}
              <Input className="mt-1" value={editName} onChange={(e) => setEditName(e.target.value)} />
            </label>
            <div className="text-[12px] text-muted">
              {t('agents.workspaces')}
              <WorkspacePicker value={editWorkspaceIds} onChange={setEditWorkspaceIds} />
              <p className="mt-1 text-[10.5px] text-muted/60">{t('agents.workspacesHint')}</p>
            </div>
            <label className="text-[12px] text-muted">
              {t('agents.backend')}
              <BackendHostSelect
                machines={machines}
                backend={editBackend}
                machineId={editMachineId}
                registryIds={registryIds}
                nameOf={nameOf}
                onChange={(nextBackend, nextMachine) => {
                  setEditBackend(nextBackend)
                  setEditMachineId(nextMachine)
                  setEditModel('')
                  setEditCustomModel('')
                }}
              />
              <p className="mt-1 text-[10.5px] text-muted/60">{t('agents.backendHint')}</p>
            </label>
            <label className="text-[12px] text-muted">
              {t('agents.model')}
              <ModelSelect
                backend={editBackend}
                backendName={nameOf(editBackend)}
                value={editModel}
                customValue={editCustomModel}
                onChange={setEditModel}
                onCustomChange={setEditCustomModel}
              />
            </label>
            <label className="text-[12px] text-muted">
              {t('agents.instructions')}
              <Textarea
                className="mt-1 min-h-24"
                value={editInstructions}
                onChange={(e) => setEditInstructions(e.target.value)}
                placeholder={t('agents.instructionsPlaceholder')}
              />
              <p className="mt-1 text-[10.5px] text-muted/60">{t('agents.instructionsHint')}</p>
              <InstructionTemplates value={editInstructions} onPick={setEditInstructions} />
            </label>
            <div className="text-[12px] text-muted">
              {t('agents.approvalPolicy')}
              <ApprovalPolicy value={editAskTools} onChange={setEditAskTools} />
              <p className="mt-1 text-[10.5px] text-muted/60">{t('agents.approvalHint')}</p>
            </div>
            <label className="text-[12px] text-muted">
              {t('agents.context')}
              <Select
                className="mt-1"
                value={editSessionMode}
                onChange={(chosen) => setEditSessionMode(chosen as 'off' | 'task' | 'agent')}
              >
                <option value="off">{t('agents.contextOff')}</option>
                <option value="task">{t('agents.contextTask')}</option>
                <option value="agent">{t('agents.contextAgent')}</option>
              </Select>
            </label>
            <label className="text-[12px] text-muted">
              {t('agents.env')}
              <Textarea
                className="mt-1 min-h-24 font-mono text-[12px]"
                value={editEnv}
                onChange={(e) => setEditEnv(e.target.value)}
                placeholder={'SERVICE_API_KEY=...\nANOTHER_KEY=...'}
              />
            </label>
            {update.error && <p className="text-[12px] text-err">{String(update.error.message)}</p>}
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={() => setEditFor(null)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit" variant="primary" disabled={update.isPending}>
                {t('common.save')}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  )
}
/**
 * Creates a workspace agent. Other pages open it to add an agent where they
 * need one (a group adds it as a member) without leaving the page.
 */
export function NewAgentDialog({ trigger, onCreated }: { trigger: ReactNode; onCreated?: (agent: Agent) => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { workspaceId } = useWorkspace()
  const { data: machinesData } = useQuery({ queryKey: ['machines'], queryFn: api.machines })
  const machines = machinesData?.items ?? []
  const { data: runtimeCatalog } = useQuery({ queryKey: ['runtimes'], queryFn: api.runtimes })
  const registryIds = registryIdsByBackend(runtimeCatalog?.items ?? [], machines)
  const nameOf = runtimeNamesById(runtimeCatalog?.items ?? [], machines)
  const [open, setOpen] = useState(false)
  const [name, setName] = useState('')
  const [instructions, setInstructions] = useState('')
  const [picked, setPicked] = useState<{ backend: string; machineId: string } | null>(null)
  // Until one is picked, something that can run; machines load after the dialog.
  const { backend, machineId } = picked ?? { backend: readyBackends(machines)[0] ?? 'claude', machineId: '' }
  const [model, setModel] = useState('')
  const [customModel, setCustomModel] = useState('')
  const [askTools, setAskTools] = useState<string[]>([])
  const [sessionMode, setSessionMode] = useState<'off' | 'task' | 'agent'>('off')
  const [createWorkspaceIds, setCreateWorkspaceIds] = useState<string[]>([workspaceId])

  const create = useMutation({
    mutationFn: () =>
      api.createAgent({
        name,
        instructions,
        backend,
        model: model === '__custom' ? customModel : model,
        workspaceId: createWorkspaceIds[0] ?? workspaceId,
        workspaceIds: createWorkspaceIds,
        machineId: machineId || undefined,
        tools: askTools.length > 0 ? { approval: { ask: askTools } } : undefined,
        sessionMode,
      }),
    onSuccess: (agent) => {
      setOpen(false)
      setName('')
      setPicked(null)
      setInstructions('')
      setModel('')
      setCustomModel('')
      setAskTools([])
      setSessionMode('off')
      qc.invalidateQueries({ queryKey: ['agents'] })
      onCreated?.(agent)
    },
  })
  return (
    <Dialog
      open={open}
      onOpenChange={(value) => {
        setOpen(value)
        if (value) setCreateWorkspaceIds([workspaceId])
      }}
    >
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent title={t('agents.new')} description={t('agents.newHint')}>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            create.mutate()
          }}
        >
          <label className="text-[12px] text-muted">
            {t('common.name')}
            <Input className="mt-1" value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <div className="text-[12px] text-muted">
            {t('agents.workspaces')}
            <WorkspacePicker value={createWorkspaceIds} onChange={setCreateWorkspaceIds} />
            <p className="mt-1 text-[10.5px] text-muted/60">{t('agents.workspacesHint')}</p>
          </div>
          <label className="text-[12px] text-muted">
            {t('agents.backend')}
            <BackendHostSelect
              machines={machines}
              backend={backend}
              machineId={machineId}
              registryIds={registryIds}
                nameOf={nameOf}
              onChange={(nextBackend, nextMachine) => {
                setPicked({ backend: nextBackend, machineId: nextMachine })
                setModel('')
                setCustomModel('')
              }}
            />
            <p className="mt-1 text-[10.5px] text-muted/60">{t('agents.backendHint')}</p>
          </label>
          <label className="text-[12px] text-muted">
            {t('agents.model')}
            <ModelSelect
              backend={backend}
              backendName={nameOf(backend)}
              value={model}
              customValue={customModel}
              onChange={(next) => {
                // A model belongs to its backend, so the default stops following the machines.
                setPicked({ backend, machineId })
                setModel(next)
              }}
              onCustomChange={setCustomModel}
            />
          </label>
          <label className="text-[12px] text-muted">
            {t('agents.instructions')}
            <Textarea
              className="mt-1 min-h-24"
              value={instructions}
              onChange={(e) => setInstructions(e.target.value)}
              placeholder={t('agents.instructionsPlaceholder')}
            />
            <p className="mt-1 text-[10.5px] text-muted/60">{t('agents.instructionsHint')}</p>
            <InstructionTemplates value={instructions} onPick={setInstructions} />
          </label>
          <div className="text-[12px] text-muted">
            {t('agents.approvalPolicy')}
            <ApprovalPolicy value={askTools} onChange={setAskTools} />
            <p className="mt-1 text-[10.5px] text-muted/60">{t('agents.approvalHint')}</p>
          </div>
          <label className="text-[12px] text-muted">
            {t('agents.context')}
            <Select
              className="mt-1"
              value={sessionMode}
              onChange={(chosen) => setSessionMode(chosen as 'off' | 'task' | 'agent')}
            >
              <option value="off">{t('agents.contextOff')}</option>
              <option value="task">{t('agents.contextTask')}</option>
              <option value="agent">{t('agents.contextAgent')}</option>
            </Select>
            <p className="mt-1 text-[10.5px] text-muted/60">{t('agents.contextHint')}</p>
          </label>
          {create.error && <p className="text-[12px] text-err">{String(create.error.message)}</p>}
          <div className="mt-1 flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" variant="primary" disabled={!name || createWorkspaceIds.length === 0 || create.isPending}>
              {t('common.create')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function WorkspacePicker({
  value,
  onChange,
}: {
  value: string[]
  onChange: (value: string[]) => void
}) {
  const { workspaces } = useWorkspace()
  return (
    <div className="mt-1 flex max-h-28 flex-wrap gap-1 overflow-y-auto rounded-md border border-line2 bg-panel p-2">
      {workspaces.map((workspace) => {
        const checked = value.includes(workspace.id)
        return (
          <label
            key={workspace.id}
            className="flex cursor-pointer items-center gap-1.5 rounded px-1.5 py-1 text-[11.5px] text-muted hover:text-fg"
          >
            <Checkbox
              checked={checked}
              onChange={() =>
                onChange(
                  checked ? value.filter((id) => id !== workspace.id) : [...value, workspace.id],
                )
              }
            />
            {workspace.name}
          </label>
        )
      })}
    </div>
  )
}

function BackendHostSelect({
  machines,
  backend,
  machineId,
  registryIds,
  nameOf,
  onChange,
}: {
  machines: Machine[]
  backend: string
  machineId: string
  registryIds: Map<string, string>
  nameOf: (id: string) => string
  onChange: (backend: string, machineId: string) => void
}) {
  const { t } = useI18n()
  const groups = machines
    .filter((machine) => machine.status === 'online' || machine.id === machineId)
    .map((machine) => ({
      id: machine.id,
      machine: machine as Machine | undefined,
      label: isLocalHost(machine) ? t('acp.localHost', { name: machine.name }) : machine.name,
      backends: [...new Set([...machine.agents, ...Object.keys(machine.runtimes ?? {})])],
    }))
    .filter((group) => group.backends.length > 0)
  const any = [...new Set(groups.flatMap((group) => group.backends))].sort()
  const known = any.length > 0 ? any : ['claude', 'codex', 'opencode', 'deepseek', 'gemini', 'cursor', 'qwen']
  const readyAnywhere = readyBackends(machines)
  const isReady = (id: string, machine?: Machine) => (machine ? runtimeReady(machine, id) : readyAnywhere.includes(id))
  // What can run comes first; the rest stays, for a machine set up later.
  const sections = [{ id: '', machine: undefined as Machine | undefined, label: t('agents.anyCompatibleHost'), backends: known }, ...groups]
    .map((section) => ({ ...section, backends: [...section.backends].sort((a, b) => Number(isReady(b, section.machine)) - Number(isReady(a, section.machine))) }))
  const selectedHost = groups.find((group) => group.id === machineId)
  const icon = (value: string) => <AgentIcon registryId={registryIds.get(value)} name={value} className="h-3.5 w-3.5" />

  const options = sections.flatMap((section) =>
    section.backends.map((id) => ({
      value: `${section.id}::${id}`,
      label: nameOf(id),
      icon: icon(id),
      hint: isReady(id, section.machine) ? undefined : t('agents.notReady'),
      detail: `· ${section.machine ? section.label : t('agents.anyHost')}`,
      group: {
        id: section.id || 'any',
        label: (
          <>
            {section.machine && <OsIcon labels={section.machine.labels} className="h-3 w-3" />}
            <span className="truncate">{section.label}</span>
            {section.machine && <StatusDot online={section.machine.status === 'online'} />}
          </>
        ),
      },
    })),
  )

  return (
    <>
      <Picker
        className="mt-1"
        value={`${selectedHost ? machineId : ''}::${backend}`}
        options={options}
        placeholder={nameOf(backend)}
        onChange={(next) => {
          const [host, ...id] = next.split('::')
          onChange(id.join('::'), host)
        }}
      />
      {machines.length > 0 && !isReady(backend, selectedHost?.machine) && (
        <p className="mt-1 text-[11px] text-warn">
          {t('agents.notReadyHint', { backend: nameOf(backend) })}{' '}
          <Link to={`/machines/registry?q=${encodeURIComponent(backend)}${selectedHost ? `&host=${encodeURIComponent(machineId)}` : ''}`} className="underline">
            {t('machines.goInstall')}
          </Link>
        </p>
      )}
    </>
  )
}

function ModelSelect({
  backend,
  backendName,
  value,
  customValue,
  onChange,
  onCustomChange,
}: {
  backend: string
  backendName: string
  value: string
  customValue: string
  onChange: (value: string) => void
  onCustomChange: (value: string) => void
}) {
  const { t } = useI18n()
  const options = MODEL_OPTIONS[backend] ?? []
  return (
    <>
      <Select
        className="mt-1"
        value={value}
        onChange={onChange}
      >
        <option value="">{t('agents.defaultModel')} · {backendName}</option>
        {options.map((option) => (
          <option key={option} value={option}>
            {option}
          </option>
        ))}
        <option value="__custom">{t('agents.customModel')}</option>
      </Select>
      {value === '__custom' && (
        <Input
          className="mt-1"
          value={customValue}
          onChange={(event) => onCustomChange(event.target.value)}
          placeholder={t('agents.modelId')}
        />
      )}
    </>
  )
}

const APPROVAL_PRESETS = ['Bash', 'Edit', 'Write', 'Read', 'WebFetch', 'MCP']

function ApprovalPolicy({ value, onChange }: { value: string[]; onChange: (value: string[]) => void }) {
  const { t } = useI18n()
  const [draft, setDraft] = useState('')
  const toggle = (tool: string) => {
    onChange(value.includes(tool) ? value.filter((item) => item !== tool) : [...value, tool])
  }
  const add = () => {
    const tool = draft.trim()
    if (tool && !value.includes(tool)) onChange([...value, tool])
    setDraft('')
  }
  return (
    <div className="mt-1 flex flex-col gap-2">
      <div className="flex flex-wrap gap-1">
        {APPROVAL_PRESETS.map((tool) => (
          <button
            key={tool}
            type="button"
            onClick={() => toggle(tool)}
            className={
              value.includes(tool)
                ? 'rounded border border-warn/40 bg-warn/10 px-1.5 py-0.5 text-[10.5px] text-warn'
                : 'rounded border border-line px-1.5 py-0.5 text-[10.5px] text-muted hover:text-fg'
            }
          >
            {tool}
          </button>
        ))}
      </div>
      <div className="flex gap-1">
        <Input
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter' && !isComposing(event)) {
              event.preventDefault()
              add()
            }
          }}
          placeholder={t('agents.customTool')}
          className="h-7 text-[11px]"
        />
        <Button type="button" variant="secondary" size="sm" onClick={add}>{t('common.add')}</Button>
      </div>
      {value.length > 0 && (
        <div className="flex flex-wrap gap-1">
          {value.map((tool) => (
            <span key={tool} className="flex items-center gap-1 rounded bg-panel2 px-1.5 py-0.5 text-[10.5px] text-muted">
              {tool}
              <button type="button" onClick={() => toggle(tool)} className="hover:text-fg">×</button>
            </span>
          ))}
        </div>
      )}
    </div>
  )
}

const INSTRUCTION_TEMPLATES = ['investigate', 'fix', 'review', 'requirement'] as const

/** Starting points for an agent's instructions; the text stays editable. */
function InstructionTemplates({ value, onPick }: { value: string; onPick: (text: string) => void }) {
  const { t } = useI18n()
  return (
    <span className="mt-1.5 flex flex-wrap items-center gap-1.5 text-[10.5px] text-muted/70">
      {t('agents.templates')}
      {INSTRUCTION_TEMPLATES.map((id) => (
        <button
          key={id}
          type="button"
          className="rounded border border-line2 px-1.5 py-0.5 text-muted hover:bg-panel2 hover:text-fg"
          onClick={async () => {
            if (value.trim() && !(await confirmAction({ action: t('groups.charterTemplate'), message: t('agents.templateReplace') }))) return
            onPick(t(`agents.template.${id}`))
          }}
        >
          {t(`agents.template.${id}.name`)}
        </button>
      ))}
    </span>
  )
}
