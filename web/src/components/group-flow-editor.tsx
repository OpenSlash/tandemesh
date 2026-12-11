import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowDown, ArrowUp, Loader2, Plus, RotateCcw, Sparkles, Trash2 } from 'lucide-react'
import { Link } from 'react-router-dom'
import { api, type GroupFlowDraft, type GroupStep, type GroupStepKind, type GroupTaskKind } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'
import { GroupFlowGraph } from './group-flow-graph'
import { Select } from './ui/select'
import { confirmAction } from './ui/ask'

const KINDS: GroupStepKind[] = ['plan', 'confirm', 'work', 'review', 'summary']
const TASK_KINDS: GroupTaskKind[] = ['investigate', 'bug', 'feature']
const select = 'h-7 rounded-md border border-line2 bg-panel px-2 text-[11.5px]'

/** Edits the order a group works in. The plane checks every save. */
export function GroupFlowEditor({
  groupId,
  members,
  charterSaved,
}: {
  groupId: string
  members: { id: string; name: string }[]
  /** False while the charter has unsaved edits: drafts read the saved one. */
  charterSaved: boolean
}) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { data } = useQuery({ queryKey: ['group-flow', groupId], queryFn: () => api.groupFlow(groupId) })
  const [steps, setSteps] = useState<GroupStep[]>([])
  // Reload only when the saved flow changes, so a refetch keeps unsaved edits and drafts.
  const savedKey = data ? JSON.stringify(data.flow.steps) : ''
  useEffect(() => {
    if (savedKey) setSteps(JSON.parse(savedKey) as GroupStep[])
  }, [savedKey])
  const saved = (view: Awaited<ReturnType<typeof api.groupFlow>>) => {
    qc.setQueryData(['group-flow', groupId], view)
    setSteps(view.flow.steps)
  }
  const save = useMutation({ mutationFn: () => api.putGroupFlow(groupId, { steps }), onSuccess: saved })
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
      if (next.status === 'ready' && next.flow) setSteps(next.flow.steps)
    }, 3000)
    return () => clearInterval(timer)
  }, [drafting, groupId])
  const reset = useMutation({ mutationFn: () => api.resetGroupFlow(groupId), onSuccess: saved })
  if (!data) return null

  const dirty = JSON.stringify(steps) !== JSON.stringify(data.flow.steps)
  const update = (i: number, patch: Partial<GroupStep>) =>
    setSteps((all) => all.map((s, j) => (j === i ? clean({ ...s, ...patch }) : s)))
  const move = (i: number, by: number) =>
    setSteps((all) => {
      const next = [...all]
      const [step] = next.splice(i, 1)
      next.splice(i + by, 0, step)
      return next
    })
  const toggleKind = (i: number, kind: GroupTaskKind) => {
    const when = steps[i].when ?? []
    update(i, { when: when.includes(kind) ? when.filter((k) => k !== kind) : [...when, kind] })
  }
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
      <p className="mt-0.5 text-[10.5px] text-muted/70">{t('groupFlow.hint')}</p>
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
      <div className="mt-2">
        <GroupFlowGraph steps={steps} nameOf={(id) => members.find((m) => m.id === id)?.name ?? id} />
      </div>
      <ol className="mt-2 space-y-1.5">
        {steps.map((step, i) => (
          <li key={i} className="rounded border border-line2/60 px-2 py-1.5">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="w-4 text-[11px] text-muted">{i + 1}</span>
              <Select size="sm" value={step.kind} onChange={(chosen) => update(i, { kind: chosen as GroupStepKind })}>
                {KINDS.map((k) => (
                  <option key={k} value={k}>
                    {t(`groupRun.phase.${k}`)}
                  </option>
                ))}
              </Select>
              {step.kind !== 'confirm' && (
                <Select size="sm" value={step.agentId ?? ''} onChange={(chosen) => update(i, { agentId: chosen })}>
                  <option value="">{t(`groupFlow.owner.${step.kind}`)}</option>
                  {members.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.name}
                    </option>
                  ))}
                </Select>
              )}
              {step.kind === 'review' && (
                <label className="flex items-center gap-1 text-[11px] text-muted">
                  {t('groupFlow.rounds')}
                  <input
                    type="number"
                    min={1}
                    max={5}
                    className={`${select} w-12`}
                    value={step.maxRounds || 3}
                    onChange={(e) => update(i, { maxRounds: Number(e.target.value) })}
                  />
                </label>
              )}
              <span className="ml-auto flex items-center gap-1">
                {TASK_KINDS.map((k) => (
                  <button
                    key={k}
                    type="button"
                    onClick={() => toggleKind(i, k)}
                    className={`rounded px-1.5 py-0.5 text-[10.5px] ${
                      step.when?.includes(k) ? 'bg-accent2/15 text-accent2' : 'text-muted/70 hover:text-fg'
                    }`}
                  >
                    {t(`groupFlow.kind.${k}`)}
                  </button>
                ))}
                <Button size="sm" variant="ghost" disabled={i === 0} onClick={() => move(i, -1)} aria-label={t('groupFlow.up')}>
                  <ArrowUp className="h-3 w-3" />
                </Button>
                <Button size="sm" variant="ghost" disabled={i === steps.length - 1} onClick={() => move(i, 1)} aria-label={t('groupFlow.down')}>
                  <ArrowDown className="h-3 w-3" />
                </Button>
                <Button size="sm" variant="ghost" onClick={() => setSteps((all) => all.filter((_, j) => j !== i))} aria-label={t('common.remove')}>
                  <Trash2 className="h-3 w-3" />
                </Button>
              </span>
            </div>
            {step.kind === 'work' && step.agentId && (
              <input
                className="mt-1.5 h-7 w-full rounded-md border border-line2 bg-panel px-2 text-[12px]"
                value={step.prompt ?? ''}
                placeholder={t('groupFlow.promptPlaceholder')}
                onChange={(e) => update(i, { prompt: e.target.value })}
              />
            )}
          </li>
        ))}
      </ol>
      <p className="mt-1 text-[10.5px] text-muted/70">{t('groupFlow.kindHint')}</p>
      {startDraft.error && <p className="mt-2 text-[11.5px] text-err">{String(startDraft.error.message)}</p>}
      {problems.length > 0 && (
        <ul className="mt-2 space-y-0.5 rounded border border-err/40 bg-err/5 px-2 py-1.5 text-[11.5px] text-err">
          {problems.map((p) => (
            <li key={p}>{p}</li>
          ))}
        </ul>
      )}
      <div className="mt-2 flex items-center gap-2">
        <Button size="sm" variant="ghost" onClick={() => setSteps((all) => [...all, { kind: 'work' }])}>
          <Plus className="h-3.5 w-3.5" /> {t('groupFlow.add')}
        </Button>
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

/** Drops fields the step's kind does not use, so the plane does not reject them. */
function clean(step: GroupStep): GroupStep {
  const out: GroupStep = { ...step }
  if (out.kind === 'confirm' || !out.agentId) delete out.agentId
  if (out.kind !== 'review') delete out.maxRounds
  if (out.kind !== 'work' || !out.agentId) delete out.prompt
  if (out.when && out.when.length === 0) delete out.when
  return out
}
