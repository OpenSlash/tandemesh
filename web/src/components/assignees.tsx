import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Bot, UsersRound } from 'lucide-react'
import { api, type Agent, type Group, type Task } from '../lib/api'
import { useAgentName } from '../lib/agent-label'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { AgentRuntimeIcon } from './agent-name'
import { useSourceName } from './source'
import { Select } from './ui/select'

const FACE = 'relative inline-flex h-6 w-6 shrink-0 items-center justify-center text-xs font-semibold'

// Agents and groups are squares, so none is taken for a person.
const WORKER = 'rounded-md border border-line2 bg-panel2 text-fg'

// Each person keeps one color wherever they show, picked from their name.
// Solid mid tones read on the light and the dark theme alike.
const PERSON_COLORS = [
  ['bg-sky-600', 'border-sky-600 text-sky-600'],
  ['bg-emerald-600', 'border-emerald-600 text-emerald-600'],
  ['bg-amber-600', 'border-amber-600 text-amber-600'],
  ['bg-rose-600', 'border-rose-600 text-rose-600'],
  ['bg-violet-600', 'border-violet-600 text-violet-600'],
  ['bg-teal-600', 'border-teal-600 text-teal-600'],
  ['bg-indigo-600', 'border-indigo-600 text-indigo-600'],
  ['bg-orange-600', 'border-orange-600 text-orange-600'],
]

function colorOf(name: string): string[] {
  let hash = 0
  for (const ch of name) hash = (hash * 31 + ch.charCodeAt(0)) >>> 0
  return PERSON_COLORS[hash % PERSON_COLORS.length]
}

/**
 * A person as a round face with their first letter: solid for someone on the
 * task's platform (the row already shows which), a ring for a member here.
 */
export function PersonFace({ name, member, mine, title }: { name: string; member?: boolean; mine?: boolean; title: string }) {
  const [solid, ring] = colorOf(name)
  return (
    <span
      title={title}
      className={cn(
        FACE,
        'rounded-full',
        member ? cn('border-2', ring) : cn('text-white', solid),
        mine && 'ring-2 ring-accent2 ring-offset-1 ring-offset-bg',
      )}
    >
      {Array.from(name)[0]?.toUpperCase() ?? '?'}
    </span>
  )
}

/** An agent's face wherever one shows: a square with its runtime's icon, or a robot when that is not known. */
export function AgentFace({ id, title, className }: { id?: string; title?: string; className?: string }) {
  const robot = <Bot className="h-[14px] w-[14px]" />
  return (
    <span title={title} className={cn(FACE, WORKER, className)}>
      {/* A page shared by link knows no agents and may not ask for them. */}
      {id ? <AgentRuntimeIcon id={id} className="h-[14px] w-[14px]" fallback={robot} /> : robot}
    </span>
  )
}

/**
 * Who has a task, in one place: the person on its platform, the member it is
 * given to here, and the agent or group that works on it. Each kind looks
 * different, so a person on the platform is never taken for an agent.
 */
type Face = { key: string; label: string; node: React.ReactNode }

function useFaces(task: Task, groupName: (id: string) => string): Face[] {
  const { t } = useI18n()
  const agentName = useAgentName()
  const sourceName = useSourceName()
  const { data: me } = useQuery({ queryKey: ['me'], queryFn: () => api.me() })
  const local = task.origin === 'local' || task.provider === 'local'
  const faces: Face[] = []
  if (task.assignee) {
    const mine = Boolean(me?.name) && task.assigneeMemberId === me?.name
    const who = mine ? t('task.commentByYou') : task.assignee
    const title = local ? who : t('tasks.platformAssigneeOf', { source: sourceName(task.provider), who: task.assignee })
    faces.push({
      key: 'person',
      label: who,
      node: <PersonFace name={task.assignee} member={local} mine={mine} title={title} />,
    })
  }
  if (task.assigneeAgentId) {
    const name = agentName(task.assigneeAgentId)
    faces.push({
      key: 'agent',
      label: name,
      node: <AgentFace id={task.assigneeAgentId} title={t('tasks.agentAssigneeOf', { who: name })} />,
    })
  } else if (task.assigneeGroupId) {
    const name = groupName(task.assigneeGroupId)
    faces.push({
      key: 'group',
      label: name,
      node: (
        <span title={t('tasks.groupAssigneeOf', { who: name })} className={cn(FACE, WORKER)}>
          <UsersRound className="h-[14px] w-[14px]" />
        </span>
      ),
    })
  }
  return faces
}

export function Assignees({ task, groupName }: { task: Task; groupName: (id: string) => string }) {
  const { t } = useI18n()
  const faces = useFaces(task, groupName)
  if (faces.length === 0) return <span className="text-dim">{t('tasks.unassigned')}</span>
  // Names show on hover; the faces alone keep the column narrow.
  return (
    <span className="inline-flex items-center gap-1.5 align-middle" aria-label={faces.map((face) => face.label).join(', ')}>
      {faces.map((face) => (
        <span key={face.key}>{face.node}</span>
      ))}
    </span>
  )
}

/**
 * Who has a task, with one way to change it. "Me" is the person: on the
 * task's platform through your linked account, or here for a local task.
 * An agent or group is who works on it in Tandemesh, and replaces the last.
 */
export function AssigneePanel({ task, agents, groups, inline, className }: { task: Task; agents: Agent[]; groups: Group[]; inline?: boolean; className?: string }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const groupName = (id: string) => groups.find((g) => g.id === id)?.name ?? id
  const faces = useFaces(task, groupName)
  const { data: me } = useQuery({ queryKey: ['me'], queryFn: () => api.me() })
  const local = task.origin === 'local' || task.provider === 'local'
  const mine = Boolean(me?.name) && task.assigneeMemberId === me?.name
  const assign = useMutation({
    mutationFn: async (choice: string) => {
      const [kind, ...rest] = choice.split(':')
      const id = rest.join(':')
      if (kind === 'me') {
        const name = me?.name ?? ''
        if (local) await api.assignLocalMember(task.id, name, name, false)
        else await api.assignTaskMember(task.id, name)
      } else if (kind === 'agent') await api.assignTask(task.id, { agentId: id })
      else if (kind === 'group') await api.assignTask(task.id, { groupId: id })
    },
    onSuccess: () => {
      for (const key of ['task', 'drawer-task', 'task-activity']) qc.invalidateQueries({ queryKey: [key, task.id] })
      qc.invalidateQueries({ queryKey: ['tasks'] })
    },
  })
  const workers = agents.filter((a) => !a.role)
  const picker = (
      <Select
        size="sm"
        className={inline ? undefined : 'mt-2 w-full max-w-none'}
        value=""
        onChange={(choice) => choice && assign.mutate(choice)}
      >
        <option value="">{assign.isPending ? t('common.loading') : t('tasks.assignTo')}</option>
        {me?.name && !mine && <option value="me">{t('tasks.ownerMe')}</option>}
        {workers.length > 0 && (
          <optgroup label={t('tasks.agent')}>
            {workers.map((a) => (
              <option key={a.id} value={`agent:${a.id}`} disabled={task.assigneeAgentId === a.id}>
                {a.name}
              </option>
            ))}
          </optgroup>
        )}
        {groups.length > 0 && (
          <optgroup label={t('tasks.group')}>
            {groups.map((g) => (
              <option key={g.id} value={`group:${g.id}`} disabled={task.assigneeGroupId === g.id}>
                {g.name}
              </option>
            ))}
          </optgroup>
        )}
      </Select>
  )
  const error = assign.error && <p className="text-xs text-err">{String(assign.error.message)}</p>
  if (inline) {
    return (
      <span className={cn('inline-flex items-center gap-2', className)}>
        <Assignees task={task} groupName={groupName} />
        {picker}
        {error}
      </span>
    )
  }
  return (
    <div className={className}>
      {faces.length === 0 ? (
        <p className="text-sm text-dim">{t('tasks.unassigned')}</p>
      ) : (
        <ul className="space-y-1.5">
          {faces.map((face) => (
            <li key={face.key} className="flex min-w-0 items-center gap-2 text-sm">
              {face.node}
              <span className="truncate">{face.label}</span>
            </li>
          ))}
        </ul>
      )}
      {picker}
      {error}
    </div>
  )
}
