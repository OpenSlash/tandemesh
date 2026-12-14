import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2, RotateCcw, Sparkles } from 'lucide-react'
import { Link } from 'react-router-dom'
import { api, type FlowStep, type GroupFlowDraft, type GroupFlowView } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'
import { confirmAction } from './ui/ask'
import { FlowGraph } from './flow-graph'
import { FlowStepsEditor } from './flow-editor'

/**
 * Edits the order a group works in, in the same steps as every flow: slots
 * name a role or a member. The plane checks every save.
 */
export function GroupFlowEditor({
  groupId,
  members,
  charterSaved,
}: {
  groupId: string
  members: string[]
  /** False while the charter has unsaved edits: drafts read the saved one. */
  charterSaved: boolean
}) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { data } = useQuery({ queryKey: ['group-flow', groupId], queryFn: () => api.groupFlow(groupId) })
  const [steps, setSteps] = useState<FlowStep[]>([])
  // Reload only when the saved flow changes, so a refetch keeps unsaved edits and drafts.
  const savedKey = data ? JSON.stringify(data.spec.steps) : ''
  useEffect(() => {
    if (savedKey) setSteps(JSON.parse(savedKey) as FlowStep[])
  }, [savedKey])
  const saved = (view: GroupFlowView) => {
    qc.setQueryData(['group-flow', groupId], view)
    setSteps(view.spec.steps)
  }
  const save = useMutation({ mutationFn: () => api.putGroupOwnFlow(groupId, steps), onSuccess: saved })
  const [draft, setDraft] = useState<GroupFlowDraft | null>(null)
  const startDraft = useMutation({ mutationFn: () => api.draftGroupFlow(groupId), onSuccess: setDraft })
  const drafting = draft?.status === 'drafting'
  useEffect(() => {
    if (!drafting) return
    const timer = setInterval(async () => {
      const next = await api.groupFlowDraft(groupId).catch(() => null)
      if (!next) return
      setDraft(next)
      // The draft goes into the editor; nothing is kept until Save.
      if (next.status === 'ready' && next.spec) setSteps(next.spec.steps)
    }, 3000)
    return () => clearInterval(timer)
  }, [drafting, groupId])
  const reset = useMutation({ mutationFn: () => api.resetGroupFlow(groupId), onSuccess: saved })
  if (!data) return null

  const dirty = JSON.stringify(steps) !== savedKey
  const problems = save.error
    ? String(save.error.message).split('\n')
    : draft?.status === 'ready' && dirty
      ? draft.errors
      : dirty
        ? []
        : data.errors

  return (
    <section>
      <div className="flex items-center gap-2">
        <h3 className="text-[12px] font-medium">{t('groupFlow.title')}</h3>
        <span className="rounded bg-panel2 px-1.5 text-[10.5px] text-muted">
          {data.custom ? t('groupFlow.custom') : t('groupFlow.default')}
        </span>
      </div>
      <p className="mt-0.5 text-[10.5px] text-muted/70">{t('flows.hint')}</p>
      {draft && (
        <div className="mt-2 rounded border border-line2/60 bg-panel2/40 px-2 py-1.5 text-[11.5px]">
          {drafting && (
            <span className="flex items-center gap-1.5 text-muted">
              <Loader2 className="h-3 w-3 animate-spin" /> {t('groupFlow.drafting', { attempt: draft.attempt })}
              <Link to={`/runs/${draft.runId}`} className="text-accent2 hover:underline">
                {t('groupRun.openRun')}
              </Link>
            </span>
          )}
          {draft.status === 'ready' && <p className="text-muted">{t('groupFlow.draftReady')}</p>}
          {draft.status === 'failed' && <p className="text-err">{draft.error}</p>}
          {draft.notes && <p className="mt-1 whitespace-pre-wrap">{draft.notes}</p>}
        </div>
      )}
      <div className="mt-2 space-y-2">
        <FlowGraph steps={steps} />
        <FlowStepsEditor steps={steps} onChange={setSteps} members={members} />
      </div>
      {startDraft.error && <p className="mt-2 text-[11.5px] text-err">{String(startDraft.error.message)}</p>}
      {problems.length > 0 && (
        <ul className="mt-2 space-y-0.5 rounded border border-err/40 bg-err/5 px-2 py-1.5 text-[11.5px] text-err">
          {problems.map((p) => (
            <li key={p}>{p}</li>
          ))}
        </ul>
      )}
      <div className="mt-2 flex items-center gap-2">
        <Button
          size="sm"
          variant="ghost"
          disabled={!charterSaved || drafting || startDraft.isPending}
          title={charterSaved ? undefined : t('groupFlow.saveCharterFirst')}
          onClick={() => startDraft.mutate()}
        >
          <Sparkles className="h-3.5 w-3.5" /> {t('groupFlow.draft')}
        </Button>
        {data.custom && (
          <Button
            size="sm"
            variant="ghost"
            disabled={reset.isPending}
            onClick={async () => {
              if (await confirmAction({ action: t('groupFlow.reset'), message: t('groupFlow.resetConfirm') })) reset.mutate()
            }}
          >
            <RotateCcw className="h-3.5 w-3.5" /> {t('groupFlow.reset')}
          </Button>
        )}
        <Button size="sm" variant="primary" className="ml-auto" disabled={!dirty || save.isPending} onClick={() => save.mutate()}>
          {t('common.save')}
        </Button>
      </div>
    </section>
  )
}
