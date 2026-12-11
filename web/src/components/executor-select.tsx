import { UsersRound } from 'lucide-react'
import type { Agent, Group } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Select } from './ui/select'
import { useAgentName } from '../lib/agent-label'
import { AgentRuntimeIcon } from './agent-name'

/** A task's executor: one agent or one group, never both. */
export interface Executor {
  agentId?: string
  groupId?: string
}

/**
 * One list for a task's executor, agents and groups shown apart. An executor
 * no longer listed (deleted, another workspace) still shows by its id.
 */
export function ExecutorSelect({
  agents,
  groups,
  value,
  onChange,
  className,
  size,
  emptyLabel,
}: {
  agents: Agent[]
  groups: Group[]
  value: Executor
  onChange: (value: Executor) => void
  className?: string
  size?: 'md' | 'sm'
  /** The empty choice's label; it reads as a prompt unless given. */
  emptyLabel?: string
}) {
  const { t } = useI18n()
  const agentName = useAgentName()
  const current = value.groupId ? `group:${value.groupId}` : value.agentId ? `agent:${value.agentId}` : ''
  const missingAgent = value.agentId && !value.groupId && !agents.some((a) => a.id === value.agentId)
  const missingGroup = value.groupId && !groups.some((g) => g.id === value.groupId)
  return (
    <Select
      className={className}
      size={size}
      value={current}
      icon={(choice) =>
        choice.startsWith('agent:') ? (
          <AgentRuntimeIcon id={choice.slice('agent:'.length)} className="h-3.5 w-3.5" />
        ) : choice ? (
          <UsersRound className="h-3.5 w-3.5 shrink-0" />
        ) : null
      }
      onChange={(chosen) => {
        const [kind, ...rest] = chosen.split(':')
        const id = rest.join(':')
        onChange(kind === 'group' ? { groupId: id } : kind === 'agent' ? { agentId: id } : {})
      }}
    >
      <option value="">{emptyLabel ?? t('tasks.executor')}</option>
      <optgroup label={t('tasks.agent')}>
        {missingAgent && <option value={`agent:${value.agentId}`}>{agentName(value.agentId)}</option>}
        {agents.map((a) => (
          <option key={a.id} value={`agent:${a.id}`}>
            {a.name}
          </option>
        ))}
      </optgroup>
      {(groups.length > 0 || missingGroup) && (
        <optgroup label={t('tasks.group')}>
          {missingGroup && <option value={`group:${value.groupId}`}>{value.groupId}</option>}
          {groups.map((g) => (
            <option key={g.id} value={`group:${g.id}`}>
              {g.name}
            </option>
          ))}
        </optgroup>
      )}
    </Select>
  )
}
