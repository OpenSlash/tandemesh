import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Bot, Crown, Plus, Trash2, UserPlus, UsersRound, Workflow } from 'lucide-react'
import { api, type Group } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { Dialog, DialogContent, DialogTrigger } from '../components/ui/dialog'
import { NewAgentDialog } from './agents'
import { CharterEditor, charterToDisplay } from '../components/charter-editor'
import { AgentTabs } from '../components/agent-tabs'
import { GroupFlowEditor } from '../components/group-flow-editor'
import { Select } from '../components/ui/select'
import { confirmAction } from '../components/ui/ask'
import { Textarea } from '../components/ui/textarea'
import { useAgentName } from '../lib/agent-label'
import { AgentName, AgentSelect } from '../components/agent-name'

const ROLES = ['lead', 'implementer', 'reviewer'] as const
export default function GroupsPage() {
  const { t } = useI18n()
  const { workspaceId, workspaces } = useWorkspace()
  const [searchParams] = useSearchParams()
  const all = searchParams.get('scope') === 'all'
  const scope = all ? 'all' : workspaceId
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')

  const { data, isLoading } = useQuery({
    queryKey: ['groups', scope],
    queryFn: () => api.groups(scope),
  })
  const groups = data?.items ?? []
  const agentName = useAgentName()

  const create = useMutation({
    mutationFn: () => api.createGroup({ workspaceId, name, description }),
    onSuccess: (group) => {
      setOpen(false)
      setName('')
      setDescription('')
      qc.invalidateQueries({ queryKey: ['groups'] })
      navigate(`/groups/${group.id}`)
    },
  })

  return (
    <div className="px-6 py-5">
      <AgentTabs all={all} />
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-[18px] font-semibold tracking-tight">{t('page.groups')}</h1>
          <p className="mt-0.5 text-[12px] text-muted">{t('groups.subtitle')}</p>
        </div>
        {/* A group is made in its workspace. */}
        {!all && (
          <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>
              <Button variant="primary" size="sm">
                <Plus className="h-3.5 w-3.5" /> {t('groups.new')}
              </Button>
            </DialogTrigger>
            <DialogContent title={t('groups.new')} description={t('groups.newHint')}>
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
                <label className="text-[12px] text-muted">
                  {t('groups.instructions')}
                  <Textarea
                    className="mt-1"
                    rows={5}
                    value={description}
                    placeholder={t('groups.instructionsPlaceholder')}
                    onChange={(e) => setDescription(e.target.value)}
                  />
                </label>
                {create.error && <p className="text-[12px] text-err">{String(create.error.message)}</p>}
                <div className="flex justify-end gap-2">
                  <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
                    {t('common.cancel')}
                  </Button>
                  <Button type="submit" variant="primary" disabled={!name.trim() || create.isPending}>
                    {t('common.create')}
                  </Button>
                </div>
              </form>
            </DialogContent>
          </Dialog>
        )}
      </div>

      {isLoading && <p className="mt-6 text-[12px] text-muted">{t('common.loading')}</p>}

      <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
        {groups.map((group) => (
          <GroupCard
            key={group.id}
            group={group}
            workspace={all ? (workspaces.find((w) => w.id === group.workspaceId)?.name ?? group.workspaceId) : undefined}
            agentName={agentName}
            onOpen={() => navigate(`/groups/${group.id}${all ? '?scope=all' : ''}`)}
          />
        ))}
      </div>
      {!isLoading && groups.length === 0 && <p className="mt-4 text-[12px] text-muted">{t('groups.empty')}</p>}
    </div>
  )
}

/** One group in the list: its charter, members and flow at a glance. */
function GroupCard({ group, workspace, agentName, onOpen }: { group: Group; /** Named where groups of several are listed. */ workspace?: string; agentName: (id: string) => string; onOpen: () => void }) {
  const { t } = useI18n()
  const { data } = useQuery({ queryKey: ['group', group.id], queryFn: () => api.group(group.id) })
  const members = data?.members ?? []
  return (
    <div onClick={onOpen} className="cursor-pointer rounded-lg border border-line bg-panel/40 p-3 hover:border-line2">
      <div className="flex items-center gap-2">
        <UsersRound className="h-3.5 w-3.5 text-accent2" />
        <span className="text-[13px] font-medium">{group.name}</span>
        <span className="ml-auto flex items-center gap-1 text-[10.5px] text-muted">
          <Workflow className="h-3 w-3" />
          {group.ownFlow || group.flow
            ? t('groups.flowSteps', { count: (group.ownFlow ?? group.flow)?.steps.length ?? 0 })
            : t('groupFlow.default')}
        </span>
      </div>
      {workspace && <p className="mt-1 text-[10.5px] text-muted">{t('groups.workspace', { name: workspace })}</p>}
      {group.description && (
        <p className="mt-1 line-clamp-2 text-[11px] text-muted">{charterToDisplay(group.description, agentName)}</p>
      )}
      <div className="mt-2 flex flex-wrap gap-1 text-[10px]">
        {members.map((m) => (
          <span key={m.agentId} className="inline-flex items-center gap-1 rounded border border-line2 px-1.5 py-0.5 text-muted">
            {m.role === 'lead' && <Crown className="h-3 w-3 text-accent2" />}
            <AgentName id={m.agentId} />
            <span className="text-muted/60">· {t(`roles.${m.role || 'implementer'}`)}</span>
          </span>
        ))}
        {data && members.length === 0 && <span className="text-muted">{t('groups.noMembers')}</span>}
      </div>
    </div>
  )
}

/** A group's own page: charter, members, flow and memory. */
export function GroupDetailPage() {
  const { t } = useI18n()
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const list = searchParams.get('scope') === 'all' ? '/groups?scope=all' : '/groups'
  const { data, isLoading } = useQuery({ queryKey: ['group', id], queryFn: () => api.group(id) })
  return (
    <div className="px-6 py-5">
      <div className="flex items-center gap-2">
        <Link to={list} className="text-muted hover:text-fg" aria-label={t('common.back')}>
          <ArrowLeft className="h-4 w-4" />
        </Link>
        <span className="text-[12px] text-muted">{t('page.groups')}</span>
      </div>
      {isLoading && <p className="mt-6 text-[12px] text-muted">{t('common.loading')}</p>}
      {data && <GroupDetail key={data.group.id} group={data.group} onDeleted={() => navigate(list)} />}
    </div>
  )
}

function GroupDetail({ group, onDeleted }: { group: Group; onDeleted: () => void }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const [name, setName] = useState(group.name)
  const [description, setDescription] = useState(group.description)
  const [agentId, setAgentId] = useState('')
  const [role, setRole] = useState<string>('implementer')
  const [addOpen, setAddOpen] = useState(false)
  const [lesson, setLesson] = useState('')
  useEffect(() => {
    setName(group.name)
    setDescription(group.description)
  }, [group.name, group.description])

  const { data: detail } = useQuery({ queryKey: ['group', group.id], queryFn: () => api.group(group.id) })
  const { data: agentsData } = useQuery({
    queryKey: ['agents', group.workspaceId],
    queryFn: () => api.agents(group.workspaceId),
  })
  const { data: memoryData } = useQuery({
    queryKey: ['group-memories', group.id],
    queryFn: () => api.groupMemories(group.id),
  })
  const members = detail?.members ?? []
  const agents = agentsData?.items ?? []
  const candidates = agents.filter((a) => !members.some((m) => m.agentId === a.id))
  const agentName = useAgentName()
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['group', group.id] })
    qc.invalidateQueries({ queryKey: ['group-flow', group.id] })
    qc.invalidateQueries({ queryKey: ['groups'] })
  }

  const save = useMutation({ mutationFn: () => api.updateGroup(group.id, { name, description }), onSuccess: refresh })
  const remove = useMutation({
    mutationFn: () => api.deleteGroup(group.id),
    onSuccess: () => {
      onDeleted()
      qc.invalidateQueries({ queryKey: ['groups'] })
    },
  })
  const setMember = useMutation({
    mutationFn: (body: { agentId: string; role: string }) => api.addGroupMember(group.id, body),
    onSuccess: () => {
      setAgentId('')
      refresh()
    },
  })
  const addMember = (id: string) =>
    setMember.mutate({ agentId: id, role }, { onSuccess: () => setAddOpen(false) })
  const removeMember = useMutation({
    mutationFn: (id: string) => api.removeGroupMember(group.id, id),
    onSuccess: refresh,
  })
  const addLesson = useMutation({
    mutationFn: () => api.addGroupMemory(group.id, lesson),
    onSuccess: () => {
      setLesson('')
      qc.invalidateQueries({ queryKey: ['group-memories', group.id] })
    },
  })
  const forget = useMutation({
    mutationFn: (id: string) => api.deleteGroupMemory(group.id, id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['group-memories', group.id] }),
  })
  const dirty = name !== group.name || description !== group.description
  const error = save.error ?? remove.error ?? setMember.error ?? removeMember.error ?? addLesson.error ?? forget.error

  return (
    <div className="mt-3 space-y-4">
      <div className="grid gap-4 lg:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)]">
        <section className="rounded-lg border border-line bg-panel/30 p-4">
          <div className="flex items-center gap-2">
            <Input className="h-8 max-w-[320px] text-[14px] font-medium" value={name} onChange={(e) => setName(e.target.value)} />
            <Button
              size="sm"
              variant="ghost"
              className="ml-auto text-err"
              disabled={remove.isPending}
              onClick={async () => {
                if (await confirmAction({ action: t('common.delete'), message: t('groups.deleteConfirm', { name: group.name }), danger: true })) remove.mutate()
              }}
            >
              <Trash2 className="h-3.5 w-3.5" /> {t('common.delete')}
            </Button>
          </div>
          <div className="mt-3 text-[12px] text-muted">
            {t('groups.instructions')}
            <CharterEditor
              className="mt-1"
              rows={6}
              value={description}
              placeholder={t('groups.instructionsPlaceholder')}
              onChange={setDescription}
              members={members.map((m) => ({ id: m.agentId, name: agentName(m.agentId) }))}
              nameOf={agentName}
            />
          </div>
          <div className="mt-1 flex items-center justify-between">
            <span className="text-[10.5px] text-muted/70">{t('groups.instructionsHint')}</span>
            <Button size="sm" variant="primary" disabled={!dirty || !name.trim() || save.isPending} onClick={() => save.mutate()}>
              {t('common.save')}
            </Button>
          </div>
        </section>

        <section className="rounded-lg border border-line bg-panel/30 p-4">
          <div className="flex items-center justify-between">
            <h3 className="text-[12px] font-medium">{t('groups.members')}</h3>
            <Dialog open={addOpen} onOpenChange={setAddOpen}>
              <DialogTrigger asChild>
                <Button size="sm" variant="ghost">
                  <UserPlus className="h-3.5 w-3.5" /> {t('groups.addMember')}
                </Button>
              </DialogTrigger>
              <DialogContent title={t('groups.addMember')} description={t('groups.addMemberHint')}>
                <form
                  id="add-member"
                  className="flex flex-col gap-3"
                  onSubmit={(e) => {
                    e.preventDefault()
                    addMember(agentId)
                  }}
                >
                  <label className="text-[12px] text-muted">
                    {t('common.agent')}
                    <AgentSelect className="mt-1" ids={candidates.map((a) => a.id)} value={agentId} onChange={setAgentId} empty={t('groups.pickAgent')} />
                    {candidates.length === 0 && (
                      <span className="mt-1 block text-[10.5px] text-muted/70">{t('groups.noCandidates')}</span>
                    )}
                  </label>
                  <label className="text-[12px] text-muted">
                    {t('common.role')}
                    <Select className="mt-1" value={role} onChange={setRole}>
                      {ROLES.map((r) => (
                        <option key={r} value={r}>
                          {t(`roles.${r}`)}
                        </option>
                      ))}
                    </Select>
                    <span className="mt-1 block text-[10.5px] text-muted/70">{t(`groups.roleHint.${role}`)}</span>
                  </label>
                  {setMember.error && <p className="text-[12px] text-err">{String(setMember.error.message)}</p>}
                </form>
                {/* Outside the form: React bubbles the nested dialog's submit through its portal. */}
                <div className="mt-4 flex items-center gap-2">
                  <NewAgentDialog
                    trigger={
                      <Button type="button" variant="ghost">
                        <Bot className="h-3.5 w-3.5" /> {t('groups.newAgent')}
                      </Button>
                    }
                    onCreated={(agent) => addMember(agent.id)}
                  />
                  <Button type="button" variant="ghost" className="ml-auto" onClick={() => setAddOpen(false)}>
                    {t('common.cancel')}
                  </Button>
                  <Button type="submit" form="add-member" variant="primary" disabled={!agentId || setMember.isPending}>
                    {t('common.add')}
                  </Button>
                </div>
              </DialogContent>
            </Dialog>
          </div>
          <p className="mt-0.5 text-[10.5px] text-muted/70">{t('groups.membersHint')}</p>
          <div className="mt-2 space-y-1.5">
            {members.map((m) => (
              <div key={m.agentId} className="flex items-center gap-2 rounded border border-line2/60 px-2 py-1.5">
                {m.role === 'lead' && <Crown className="h-3.5 w-3.5 text-accent2" />}
                <AgentName id={m.agentId} className="text-[12px]" />
                <Select
                  size="sm"
                  className="ml-auto"
                  value={m.role || 'implementer'}
                  onChange={(chosen) => setMember.mutate({ agentId: m.agentId, role: chosen })}
                >
                  {ROLES.map((r) => (
                    <option key={r} value={r}>
                      {t(`roles.${r}`)}
                    </option>
                  ))}
                </Select>
                <Button size="sm" variant="ghost" onClick={() => removeMember.mutate(m.agentId)} aria-label={t('common.remove')}>
                  <Trash2 className="h-3 w-3" />
                </Button>
              </div>
            ))}
            {members.length === 0 && <p className="text-[11.5px] text-muted">{t('groups.noMembers')}</p>}
          </div>
        </section>
      </div>

      <div className="rounded-lg border border-line bg-panel/30 p-4">
        <GroupFlowEditor
          groupId={group.id}
          members={members.map((m) => m.agentId)}
          charterSaved={description === group.description && !!group.description.trim()}
        />
      </div>

      <section className="rounded-lg border border-line bg-panel/30 p-4">
        <h3 className="text-[12px] font-medium">{t('groups.memory')}</h3>
        <p className="mt-0.5 text-[10.5px] text-muted/70">{t('groups.memoryHint')}</p>
        <ul className="mt-2 space-y-1">
          {(memoryData?.items ?? []).map((m) => (
            <li key={m.id} className="group flex items-start gap-2 rounded px-1.5 py-1 text-[12px] hover:bg-panel2/60">
              <span className="min-w-0 flex-1">{m.body}</span>
              {m.source && m.source !== 'manual' ? (
                <Link to={`/runs/${m.source}`} className="shrink-0 text-[10.5px] text-accent2 hover:underline">
                  {t('groups.fromRun')}
                </Link>
              ) : (
                <span className="shrink-0 text-[10.5px] text-muted">{t('groups.manual')}</span>
              )}
              <button
                className="shrink-0 text-muted opacity-0 hover:text-err group-hover:opacity-100"
                onClick={() => forget.mutate(m.id)}
                aria-label={t('common.delete')}
              >
                <Trash2 className="h-3 w-3" />
              </button>
            </li>
          ))}
          {(memoryData?.items ?? []).length === 0 && <li className="text-[11.5px] text-muted">{t('groups.noMemory')}</li>}
        </ul>
        <form
          className="mt-2 flex items-center gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            addLesson.mutate()
          }}
        >
          <Input className="h-7 flex-1 text-[12px]" value={lesson} placeholder={t('groups.lessonPlaceholder')} onChange={(e) => setLesson(e.target.value)} />
          <Button type="submit" size="sm" variant="ghost" disabled={!lesson.trim() || addLesson.isPending}>
            <Plus className="h-3.5 w-3.5" /> {t('common.add')}
          </Button>
        </form>
      </section>
      {error && <p className="text-[11.5px] text-err">{String(error.message)}</p>}
    </div>
  )
}
