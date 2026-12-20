import { useEffect, useRef, useState, type CSSProperties } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { ArrowRight } from 'lucide-react'
import { api, type Approval, type Run } from '../lib/api'
import { useAgentName } from '../lib/agent-label'
import { useI18n } from '../lib/i18n'
import { age, cn } from '../lib/utils'
import { AgentRuntimeIcon } from './agent-name'

type Stage = 'waiting' | 'running' | 'queued'
const STAGES: Stage[] = ['waiting', 'running', 'queued']
const SHOWN = 3

function stageOf(run: Run): Stage {
  if (run.status === 'waiting_approval' || run.attention?.reason === 'approval') return 'waiting'
  return run.status === 'queued' ? 'queued' : 'running'
}

const EDGE: Record<Stage, string> = { waiting: 'border-l-warn', running: 'border-l-info', queued: 'border-l-line2' }

/** An agent's runtime on a round face; busy turns an arc around it. */
function Face({ id, stage, size = 22, ring }: { id: string; stage: Stage; size?: number; ring?: boolean }) {
  return (
    <span
      className={cn(
        'flex shrink-0 items-center justify-center rounded-full bg-panel2 text-fg',
        ring && stage !== 'queued' && 'agent-busy',
        ring && stage === 'waiting' && 'agent-waiting',
      )}
      style={{ width: size, height: size }}
    >
      <AgentRuntimeIcon id={id} className="h-[13px] w-[13px]" />
    </span>
  )
}

/** What a running agent last said or did, in one line. */
function LastOutput({ runId }: { runId: string }) {
  const { data } = useQuery({ queryKey: ['run-tail', runId], queryFn: () => api.runTail(runId), refetchInterval: 3000 })
  const last = [...(data?.items ?? [])].reverse().find((item) => item.kind !== 'status' && item.text.trim())
  if (!last) return null
  const line = last.text.trim().split('\n').filter(Boolean).pop() ?? ''
  return (
    <span className="mt-1 block truncate font-mono text-[10.5px] text-fg/65">
      <span className="text-info">› </span>
      {line}
    </span>
  )
}

/**
 * The agents at work across every workspace, beside the workspace switcher:
 * their faces, stacked. Hidden while none are; opens a list that leads to each
 * run's task and answers approvals in place.
 */
export function RunningAgents({
  workspaces,
  workspaceId,
  onWorkspace,
  style,
}: {
  workspaces: { id: string; name: string }[]
  workspaceId: string
  onWorkspace: (id: string) => void
  style?: CSSProperties
}) {
  const { t } = useI18n()
  const agentName = useAgentName()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const { data } = useQuery({
    queryKey: ['runs', 'all', 'active'],
    queryFn: () => api.runs('all', 'active'),
    refetchInterval: 5000,
  })
  const runs = data?.items ?? []
  const waitingAny = runs.some((run) => stageOf(run) === 'waiting')
  const { data: approvalData } = useQuery({
    queryKey: ['approvals', 'all'],
    queryFn: () => api.approvals('all'),
    enabled: open && waitingAny,
    refetchInterval: 3000,
  })
  const approvals = new Map<string, Approval>((approvalData?.items ?? []).map((a) => [a.runId, a]))
  const decide = useMutation({
    mutationFn: ({ id, decision }: { id: string; decision: 'approved' | 'denied' }) => api.decide(id, decision),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['approvals'] })
      void qc.invalidateQueries({ queryKey: ['attention'] })
      void qc.invalidateQueries({ queryKey: ['runs', 'all', 'active'] })
    },
  })

  useEffect(() => {
    if (!open) return
    const close = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false)
    }
    const escape = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    document.addEventListener('mousedown', close)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('mousedown', close)
      document.removeEventListener('keydown', escape)
    }
  }, [open])
  useEffect(() => {
    if (runs.length === 0) setOpen(false)
  }, [runs.length])

  if (runs.length === 0) return null
  // The ones that wait on a person come first, so their face shows.
  const ordered = STAGES.flatMap((stage) => runs.filter((run) => stageOf(run) === stage))
  const names = new Map(workspaces.map((w) => [w.id, w.name]))
  const label = t('shell.runningAgents', { count: runs.length })
  const go = (to: string, run: Run) => {
    setOpen(false)
    if (run.workspaceId && run.workspaceId !== workspaceId && names.has(run.workspaceId)) onWorkspace(run.workspaceId)
    navigate(to)
  }

  return (
    <div ref={box} className="relative shrink-0" style={style}>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        title={label}
        aria-label={label}
        aria-expanded={open}
        className={cn('flex h-7 items-center gap-1.5 rounded-md px-1.5 hover:bg-panel2', open && 'bg-panel2')}
      >
        <span className="flex">
          {ordered.slice(0, SHOWN).map((run, i) => (
            <span key={run.id} className={cn('rounded-full ring-2 ring-bg', i > 0 && '-ml-1.5')}>
              <Face id={run.agentId} stage={stageOf(run)} ring />
            </span>
          ))}
        </span>
        {runs.length > SHOWN && <span className="text-[11px] tabular-nums text-muted">+{runs.length - SHOWN}</span>}
      </button>
      {open && (
        <div className="absolute left-0 top-full z-50 mt-2 w-[380px] overflow-hidden rounded-lg border border-line2 bg-panel shadow-xl">
          <div className="max-h-[65vh] overflow-y-auto py-1">
            {STAGES.map((stage) => {
              const list = ordered.filter((run) => stageOf(run) === stage)
              if (list.length === 0) return null
              return (
                <div key={stage}>
                  <div className="flex justify-between px-3 pb-1 pt-2 text-[10.5px] text-muted">
                    <span>{t(`shell.runs.${stage}`)}</span>
                    <span className="tabular-nums">{list.length}</span>
                  </div>
                  {list.map((run) => {
                    const to = run.taskId ? `/tasks/${run.taskId}` : `/runs/${run.id}`
                    const approval = stage === 'waiting' ? approvals.get(run.id) : undefined
                    return (
                      <div
                        key={run.id}
                        role="button"
                        tabIndex={0}
                        onClick={() => go(to, run)}
                        onKeyDown={(e) => e.key === 'Enter' && go(to, run)}
                        className={cn('flex cursor-pointer gap-2.5 border-l-2 py-2 pl-2.5 pr-3 hover:bg-panel2', EDGE[stage])}
                      >
                        <Face id={run.agentId} stage={stage} size={24} />
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-[12px] text-fg">{run.snapshot?.title || run.work?.id || run.id}</span>
                          <span className="mt-0.5 block truncate text-[10.5px] text-muted">
                            {agentName(run.agentId)}
                            {workspaces.length > 1 && run.workspaceId && names.has(run.workspaceId) && ` · ${names.get(run.workspaceId)}`}
                          </span>
                          {stage === 'running' && <LastOutput runId={run.id} />}
                          {approval && (
                            <>
                              {approval.command && (
                                <span className="mt-1 block truncate font-mono text-[10.5px] text-fg/65" title={approval.command}>
                                  {approval.command}
                                </span>
                              )}
                              <span className="mt-1.5 flex gap-1.5" onClick={(e) => e.stopPropagation()}>
                                <button
                                  type="button"
                                  disabled={decide.isPending}
                                  onClick={() => decide.mutate({ id: approval.id, decision: 'approved' })}
                                  className="rounded bg-warn px-2 py-0.5 text-[10.5px] font-medium text-black disabled:opacity-50"
                                >
                                  {t('approvals.approve')}
                                </button>
                                <button
                                  type="button"
                                  disabled={decide.isPending}
                                  onClick={() => decide.mutate({ id: approval.id, decision: 'denied' })}
                                  className="rounded border border-line2 px-2 py-0.5 text-[10.5px] text-muted hover:text-fg disabled:opacity-50"
                                >
                                  {t('approvals.deny')}
                                </button>
                              </span>
                            </>
                          )}
                        </span>
                        <span className="shrink-0 text-[10.5px] tabular-nums text-muted">
                          {stage === 'queued' ? '' : age(run.startedAt || run.createdAt)}
                        </span>
                      </div>
                    )
                  })}
                </div>
              )
            })}
          </div>
          <button
            type="button"
            onClick={() => {
              setOpen(false)
              navigate('/runs')
            }}
            className="flex w-full items-center justify-between border-t border-line px-3 py-2 text-[11.5px] text-muted hover:bg-panel2 hover:text-fg"
          >
            {t('shell.allRuns')}
            <ArrowRight className="h-3.5 w-3.5" />
          </button>
        </div>
      )}
    </div>
  )
}
