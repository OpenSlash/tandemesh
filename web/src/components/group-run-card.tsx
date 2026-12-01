import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Loader2, Square } from 'lucide-react'
import { api, type Agent, type Group, type GroupRun } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'

const PHASES: GroupRun['phase'][] = ['plan', 'work', 'review', 'summary']

/** How the group last worked this task: its phases and who did what. */
export function GroupRunCard({ taskId, agents, groups }: { taskId: string; agents: Agent[]; groups: Group[] }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { data } = useQuery({
    queryKey: ['task-group-runs', taskId],
    queryFn: () => api.taskGroupRuns(taskId),
    refetchInterval: (query) => (query.state.data?.items[0]?.status === 'running' ? 3000 : false),
  })
  const run = data?.items[0]
  const cancel = useMutation({
    mutationFn: () => api.cancelGroupRun(run!.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['task-group-runs', taskId] }),
  })
  if (!run) return null
  const name = (id: string) => agents.find((a) => a.id === id)?.name ?? id
  const group = groups.find((g) => g.id === run.groupId)?.name ?? run.groupId
  const current = PHASES.indexOf(run.phase)
  const running = run.status === 'running'

  return (
    <div className="overflow-hidden rounded-lg border border-line">
      <header className="flex items-center gap-2 border-b border-line bg-panel/60 px-3 py-2">
        <span className="text-[12px] font-medium">{t('groupRun.title', { group })}</span>
        <span className={`text-[11px] ${run.status === 'failed' ? 'text-err' : 'text-muted'}`}>
          {t(`groupRun.status.${run.status}`)}
          {run.round > 0 && ` · ${t('groupRun.round', { round: run.round + 1 })}`}
        </span>
        {running && (
          <Button size="sm" variant="ghost" className="ml-auto" disabled={cancel.isPending} onClick={() => cancel.mutate()}>
            <Square className="h-3 w-3" /> {t('groupRun.cancel')}
          </Button>
        )}
      </header>
      <div className="flex items-center gap-1.5 px-3 pt-2.5 text-[11px]">
        {PHASES.map((phase, i) => {
          const done = run.status === 'succeeded' || i < current
          const active = running && i === current
          return (
            <span key={phase} className="flex items-center gap-1.5">
              {i > 0 && <span className="h-px w-4 bg-line2" />}
              <span className={`flex items-center gap-1 ${active ? 'text-accent2' : done ? 'text-fg' : 'text-muted/60'}`}>
                {active ? <Loader2 className="h-3 w-3 animate-spin" /> : done ? <Check className="h-3 w-3" /> : null}
                {t(`groupRun.phase.${phase}`)}
              </span>
            </span>
          )
        })}
      </div>
      <ul className="space-y-1 px-3 py-2.5">
        {run.assignments.map((a, i) => (
          <li key={`${a.agentId}-${i}`} className="flex items-start gap-2 text-[12px]">
            <span className="shrink-0 font-medium">{name(a.agentId)}</span>
            <span className="min-w-0 flex-1 text-muted">{a.task || t('groupRun.wholeTask')}</span>
            {a.runId && (
              <Link to={`/runs/${a.runId}`} className="shrink-0 text-[11px] text-accent2 hover:underline">
                {t('groupRun.openRun')}
              </Link>
            )}
          </li>
        ))}
        {run.assignments.length === 0 && <li className="text-[11.5px] text-muted">{t('groupRun.planning')}</li>}
      </ul>
      {run.sequential && <p className="px-3 pb-2 text-[10.5px] text-muted">{t('groupRun.sequential')}</p>}
      {run.error && <p className="px-3 pb-2.5 text-[11.5px] text-err">{run.error}</p>}
    </div>
  )
}
