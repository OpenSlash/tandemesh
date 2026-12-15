import type { AgentSession } from '../lib/api'

export function TaskSessionsPanel({ sessions }: { sessions: AgentSession[] }) {
  if (sessions.length === 0) return null

  return (
    <div className="space-y-1 p-3">
      {sessions.map((session) => (
        <a key={session.id} href={`/sessions?session=${session.id}`} className="flex items-center gap-2 rounded border border-line2 px-2 py-1 text-[11px] hover:bg-panel2/50">
          <span className="truncate">{session.title || session.id}</span>
          <span className="ml-auto text-[10px] text-muted">{session.lastRunStatus ?? session.status}</span>
        </a>
      ))}
    </div>
  )
}
