import { Link, useNavigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, GitPullRequest, Loader2, MessagesSquare, Square } from 'lucide-react'
import { api, type Group, type GroupRun } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { errorMessage } from '../lib/errors'
import { Button } from './ui/button'
import { GroupFlowGraph } from './group-flow-graph'
import { useAgentName } from '../lib/agent-label'
import { AgentName } from './agent-name'
import { FlowGraph } from './flow-graph'

const PHASES: GroupRun['phase'][] = ['plan', 'work', 'review', 'summary']

/** The run's steps with their flow index, minus those limited to other task kinds. */
function stepsOf(run: GroupRun) {
  if (!run.flow) return PHASES.map((kind, index) => ({ kind, agentId: '', index }))
  return run.flow.steps
    .map((s, index) => ({ kind: s.kind, agentId: s.agentId ?? '', when: s.when, index }))
    .filter((s) => !run.kind || !s.when?.length || s.when.includes(run.kind))
}

/** How the group last worked this task: its phases and who did what. */
export function GroupRunCard({ taskId, groups }: { taskId: string; groups: Group[] }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const name = useAgentName()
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
  const navigate = useNavigate()
  const chat = useMutation({
    mutationFn: () => api.discussGroupPlan(run!.id),
    onSuccess: (session) => navigate(`/sessions/${session.id}`),
  })
  if (!run) return null
  const group = groups.find((g) => g.id === run.groupId)?.name ?? run.groupId
  const steps = stepsOf(run)
  const current = run.flow ? (run.step ?? 0) : PHASES.indexOf(run.phase)
  const running = run.status === 'running'
  const parts = run.assignments.length > 0 ? run.assignments : (run.planned ?? [])

  return (
    <div className="overflow-hidden rounded-lg border border-line">
      <header className="flex items-center gap-2 border-b border-line bg-panel/60 px-3 py-2">
        <span className="text-sm font-medium">{t('groupRun.title', { group })}</span>
        <span className={`text-xs ${run.status === 'failed' ? 'text-err' : 'text-muted'}`}>
          {t(`groupRun.status.${run.status}`)}
          {run.round > 0 && ` · ${t('groupRun.round', { round: run.round + 1 })}`}
        </span>
        <span className="ml-auto flex items-center gap-1">
          <Button size="sm" variant="ghost" disabled={chat.isPending} title={t('groupRun.chatLeadHint')} onClick={() => chat.mutate()}>
            <MessagesSquare className="h-3 w-3" /> {t('groupRun.chatLead')}
          </Button>
          {running && (
            <Button size="sm" variant="ghost" disabled={cancel.isPending} onClick={() => cancel.mutate()}>
              <Square className="h-3 w-3" /> {t('groupRun.cancel')}
            </Button>
          )}
        </span>
      </header>
      {run.spec ? (
        <div className="px-3 pt-2.5">
          <FlowGraph steps={run.spec.steps} slots={run.slots} current={run.step ?? 0} finished={run.status === 'succeeded'} />
        </div>
      ) : run.flow ? (
        <div className="px-3 pt-2.5">
          <GroupFlowGraph
            steps={run.flow.steps}
            nameOf={name}
            kind={run.kind}
            current={run.step ?? 0}
            finished={run.status === 'succeeded'}
          />
        </div>
      ) : (
        <div className="flex flex-wrap items-center gap-1.5 px-3 pt-2.5 text-xs">
          {steps.map((step, i) => {
            const done = run.status === 'succeeded' || step.index < current
            const active = running && step.index === current
            return (
              <span key={step.index} className="flex items-center gap-1.5">
                {i > 0 && <span className="h-px w-4 bg-line2" />}
                <span className={`flex items-center gap-1 ${active ? 'text-accent2' : done ? 'text-fg' : 'text-dim'}`}>
                  {active ? <Loader2 className="h-3 w-3 animate-spin" /> : done ? <Check className="h-3 w-3" /> : null}
                  {t(`groupRun.phase.${step.kind}`)}
                  {step.agentId && <> · <AgentName id={step.agentId} /></>}
                </span>
              </span>
            )
          })}
        </div>
      )}
      <ul className="space-y-1 px-3 py-2.5">
        {parts.map((a, i) => (
          <li key={`${a.agentId}-${i}`} className="flex items-start gap-2 text-sm">
            <AgentName id={a.agentId} className="shrink-0 font-medium" />
            <span className="min-w-0 flex-1 text-muted">{a.task || t('groupRun.wholeTask')}</span>
            {a.runId && (
              <Link to={`/runs/${a.runId}`} className="shrink-0 text-xs text-accent2 hover:underline">
                {t('groupRun.openRun')}
              </Link>
            )}
          </li>
        ))}
        {parts.length === 0 && <li className="text-sm text-muted">{t('groupRun.planning')}</li>}
      </ul>
      {run.sequential && <p className="px-3 pb-2 text-xs text-muted">{t('groupRun.sequential')}</p>}
      {run.error && <p className="px-3 pb-2.5 text-sm text-err">{run.error}</p>}
      {chat.error && <p className="px-3 pb-2.5 text-sm text-err">{errorMessage(chat.error)}</p>}
      {run.pullRequest && (
        <a
          href={run.pullRequest}
          target="_blank"
          rel="noreferrer"
          className="flex items-center gap-1.5 px-3 pb-2.5 text-sm text-accent2 hover:underline"
        >
          <GitPullRequest className="h-3.5 w-3.5" /> {t('groupRun.pullRequest')}
        </a>
      )}
      {!run.pullRequest && run.publishJobId && !run.publishError && (
        <p className="flex items-center gap-1.5 px-3 pb-2.5 text-sm text-muted">
          <Loader2 className="h-3.5 w-3.5 animate-spin" /> {t('groupRun.publishing')}
        </p>
      )}
      {run.publishError && (
        <p className="px-3 pb-2.5 text-sm text-err">{t('groupRun.publishFailed', { error: run.publishError })}</p>
      )}
    </div>
  )
}
