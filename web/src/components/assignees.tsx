import { useQuery } from '@tanstack/react-query'
import { UsersRound } from 'lucide-react'
import { api, type Task } from '../lib/api'
import { useAgentName } from '../lib/agent-label'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { AgentRuntimeIcon } from './agent-name'
import { useSourceName } from './source'

const FACE = 'relative inline-flex h-6 w-6 shrink-0 items-center justify-center text-[11px] font-semibold'

// Agents and groups are squares in the inverse of the page, as strong as a
// person's face but never colored like one.
const WORKER = 'rounded-md bg-fg text-bg'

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
function PersonFace({ name, member, mine, title }: { name: string; member?: boolean; mine?: boolean; title: string }) {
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

/**
 * Who has a task, in one place: the person on its platform, the member it is
 * given to here, and the agent or group that works on it. Each kind looks
 * different, so a person on the platform is never taken for an agent.
 */
export function Assignees({ task, groupName }: { task: Task; groupName: (id: string) => string }) {
  const { t } = useI18n()
  const agentName = useAgentName()
  const sourceName = useSourceName()
  const { data: me } = useQuery({ queryKey: ['me'], queryFn: () => api.me() })
  const local = task.origin === 'local' || task.provider === 'local'
  const faces: { key: string; label: string; node: React.ReactNode }[] = []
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
      node: (
        <span title={t('tasks.agentAssigneeOf', { who: name })} className={cn(FACE, WORKER)}>
          <AgentRuntimeIcon id={task.assigneeAgentId} className="h-[15px] w-[15px]" />
        </span>
      ),
    })
  } else if (task.assigneeGroupId) {
    const name = groupName(task.assigneeGroupId)
    faces.push({
      key: 'group',
      label: name,
      node: (
        <span title={t('tasks.groupAssigneeOf', { who: name })} className={cn(FACE, WORKER)}>
          <UsersRound className="h-[15px] w-[15px]" />
        </span>
      ),
    })
  }
  if (faces.length === 0) return <span className="text-muted/50">{t('tasks.unassigned')}</span>
  // Names show on hover; the faces alone keep the column narrow.
  return (
    <span className="inline-flex items-center gap-1.5 align-middle" aria-label={faces.map((face) => face.label).join(', ')}>
      {faces.map((face) => (
        <span key={face.key}>{face.node}</span>
      ))}
    </span>
  )
}
