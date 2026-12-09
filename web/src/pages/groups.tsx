import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Bot, Crown, Plus, Trash2, UserPlus, UsersRound } from 'lucide-react'
import { api, type Group } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/workspace'
import { Button } from '../components/ui/button'
import { Input } from '../components/ui/input'
import { Dialog, DialogContent, DialogTrigger } from '../components/ui/dialog'
import { NewAgentDialog } from './agents'
import { CharterEditor, charterToDisplay } from '../components/charter-editor'
import { GroupFlowEditor } from '../components/group-flow-editor'

const ROLES = ['lead', 'implementer', 'reviewer'] as const
const textarea =
  'mt-1 w-full rounded-md border border-line2 bg-panel px-2 py-1.5 text-[12.5px] text-fg placeholder:text-muted/60 focus:outline-none focus:ring-1 focus:ring-accent2'
const select = 'h-7 rounded-md border border-line2 bg-panel px-2 text-[11.5px]'
const field = 'mt-1 h-8 w-full rounded-md border border-line2 bg-panel px-2 text-[13px] text-fg'

export default function GroupsPage() {
  const { t } = useI18n()
  const { workspaceId } = useWorkspace()
  const qc = useQueryClient()
  const [selected, setSelected] = useState('')
  const [open, setOpen] = useState(false)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')

  const { data, isLoading } = useQuery({
    queryKey: ['groups', workspaceId],
    queryFn: () => api.groups(workspaceId),
  })
  const groups = data?.items ?? []
  const active = groups.find((g) => g.id === selected) ?? groups[0]
  const { data: agentsData } = useQuery({ queryKey: ['agents', workspaceId], queryFn: () => api.agents(workspaceId) })
  const agentName = (id: string) => agentsData?.items.find((a) => a.id === id)?.name ?? id

  const create = useMutation({
    mutationFn: () => api.createGroup({ workspaceId, name, description }),
    onSuccess: (group) => {
      setOpen(false)
      setName('')
      setDescription('')
      setSelected(group.id)
      qc.invalidateQueries({ queryKey: ['groups', workspaceId] })
    },
  })

  return (
    <div className="mx-auto max-w-[1180px] px-6 py-5">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-[18px] font-semibold tracking-tight">{t('page.groups')}</h1>
          <p className="mt-0.5 text-[12px] text-muted">{t('groups.subtitle')}</p>
        </div>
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
                <textarea
                  className={textarea}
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
      </div>

      {isLoading && <p className="mt-6 text-[12px] text-muted">{t('common.loading')}</p>}

      <div className="mt-4 grid grid-cols-[260px_minmax(0,1fr)] gap-4">
        <div className="space-y-2">
          {groups.map((group) => (
            <button
              key={group.id}
              onClick={() => setSelected(group.id)}
              className={`w-full rounded-lg border px-3 py-2 text-left ${
                active?.id === group.id ? 'border-accent2/50 bg-panel2' : 'border-line bg-panel/40 hover:border-line2'
              }`}
            >
              <div className="flex items-center gap-2">
                <UsersRound className="h-3.5 w-3.5 text-muted" />
                <span className="truncate text-[12.5px]">{group.name}</span>
              </div>
              {group.description && <p className="mt-0.5 truncate text-[11px] text-muted">{charterToDisplay(group.description, agentName)}</p>}
            </button>
          ))}
          {!isLoading && groups.length === 0 && <p className="text-[12px] text-muted">{t('groups.empty')}</p>}
        </div>

        {active ? (
          <GroupDetail key={active.id} group={active} onDeleted={() => setSelected('')} />
        ) : (
          <div className="rounded-lg border border-line bg-panel/30 p-4">
            <p className="text-[12px] text-muted">{t('groups.selectPrompt')}</p>
          </div>
        )}
      </div>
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
  const agentName = (id: string) => agents.find((a) => a.id === id)?.name ?? id
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['group', group.id] })
    qc.invalidateQueries({ queryKey: ['group-flow', group.id] })
    qc.invalidateQueries({ queryKey: ['groups', group.workspaceId] })
  }

  const save = useMutation({ mutationFn: () => api.updateGroup(group.id, { name, description }), onSuccess: refresh })
  const remove = useMutation({
    mutationFn: () => api.deleteGroup(group.id),
    onSuccess: () => {
      onDeleted()
      qc.invalidateQueries({ queryKey: ['groups', group.workspaceId] })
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
    <div className="space-y-4 rounded-lg border border-line bg-panel/30 p-4">
      <section>
        <div className="flex items-center gap-2">
          <Input className="h-8 max-w-[320px] text-[14px] font-medium" value={name} onChange={(e) => setName(e.target.value)} />
          <Button
            size="sm"
            variant="ghost"
            className="ml-auto text-err"
            disabled={remove.isPending}
            onClick={() => window.confirm(t('groups.deleteConfirm', { name: group.name })) && remove.mutate()}
          >
            <Trash2 className="h-3.5 w-3.5" /> {t('common.delete')}
          </Button>
        </div>
        <div className="mt-3 text-[12px] text-muted">
          {t('groups.instructions')}
          <CharterEditor
            className={textarea}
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

      <section>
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
                  <select className={field} value={agentId} onChange={(e) => setAgentId(e.target.value)}>
                    <option value="">{t('groups.pickAgent')}</option>
                    {candidates.map((a) => (
                      <option key={a.id} value={a.id}>
                        {a.name}
                      </option>
                    ))}
                  </select>
                  {candidates.length === 0 && (
                    <span className="mt-1 block text-[10.5px] text-muted/70">{t('groups.noCandidates')}</span>
                  )}
                </label>
                <label className="text-[12px] text-muted">
                  {t('common.role')}
                  <select className={field} value={role} onChange={(e) => setRole(e.target.value)}>
                    {ROLES.map((r) => (
                      <option key={r} value={r}>
                        {t(`roles.${r}`)}
                      </option>
                    ))}
                  </select>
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
              <span className="text-[12px]">{agentName(m.agentId)}</span>
              <select
                className={`${select} ml-auto`}
                value={m.role || 'implementer'}
                onChange={(e) => setMember.mutate({ agentId: m.agentId, role: e.target.value })}
              >
                {ROLES.map((r) => (
                  <option key={r} value={r}>
                    {t(`roles.${r}`)}
                  </option>
                ))}
              </select>
              <Button size="sm" variant="ghost" onClick={() => removeMember.mutate(m.agentId)} aria-label={t('common.remove')}>
                <Trash2 className="h-3 w-3" />
              </Button>
            </div>
          ))}
          {members.length === 0 && <p className="text-[11.5px] text-muted">{t('groups.noMembers')}</p>}
        </div>
      </section>

      <GroupFlowEditor
        groupId={group.id}
        members={members.map((m) => ({ id: m.agentId, name: agentName(m.agentId) }))}
        charterSaved={description === group.description && !!group.description.trim()}
      />

      <section>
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
