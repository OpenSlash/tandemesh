import { useAgentName } from '../lib/agent-label'
import { Checkbox } from './ui/checkbox'

/** Picks several agents by name. Those already picked show even when not among the choices. */
export function AgentChecklist({ ids, value, onChange }: { ids: string[]; value: string[]; onChange: (value: string[]) => void }) {
  const agentName = useAgentName()
  return (
    <div className="mt-1 flex max-h-28 flex-wrap gap-1 overflow-y-auto rounded-md border border-line2 bg-panel p-2">
      {[...new Set([...value, ...ids])].map((id) => (
        <label key={id} className="flex cursor-pointer items-center gap-1.5 rounded px-1.5 py-1 text-[11.5px] text-muted hover:text-fg">
          <Checkbox
            checked={value.includes(id)}
            onChange={(checked) => onChange(checked ? [...value, id] : value.filter((other) => other !== id))}
          />
          {agentName(id)}
        </label>
      ))}
    </div>
  )
}
