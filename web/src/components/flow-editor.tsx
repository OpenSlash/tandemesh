import { ArrowDown, ArrowUp, Plus, Trash2 } from 'lucide-react'
import { type FlowStep } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Select } from './ui/select'
import { Textarea } from './ui/textarea'
import { useAgentName } from '../lib/agent-label'

/** Slots with a name in every language; any other name shows as written. */
const BUILT_IN_SLOTS = ['implementer', 'reviewer', 'lead']

/** What a lead's split calls a task unless the flow says otherwise. */
const TASK_LABELS = ['investigate', 'bug', 'feature']

/**
 * A slot's name for people: translated when built in, the agent's name when
 * a group member's id, as written otherwise.
 */
export function useSlotName() {
  const { t } = useI18n()
  const agentName = useAgentName()
  return (slot: string) => (BUILT_IN_SLOTS.includes(slot) ? t(`roles.${slot}`) : agentName(slot) || slot)
}

/** A task label's name: translated when Tandemesh's own, as written otherwise. */
export function useLabelName() {
  const { t } = useI18n()
  return (label: string) => (TASK_LABELS.includes(label) ? t(`groupFlow.kind.${label}`) : label)
}

/**
 * Edits a group's flow. A slot is a built-in role or one of the members;
 * the plane checks every save.
 */
export function FlowStepsEditor({
  steps,
  onChange,
  members,
}: {
  steps: FlowStep[]
  onChange: (steps: FlowStep[]) => void
  members: string[]
}) {
  const { t } = useI18n()
  const slotName = useSlotName()
  const labelName = useLabelName()
  const update = (i: number, patch: Partial<FlowStep>) => onChange(steps.map((s, j) => (j === i ? clean({ ...s, ...patch }) : s)))
  const move = (i: number, by: number) => {
    const next = [...steps]
    const [step] = next.splice(i, 1)
    next.splice(i + by, 0, step)
    onChange(next)
  }
  const add = (kind: FlowStep['kind']) => {
    const step: FlowStep =
      kind === 'agent'
        ? { id: '', kind, slot: 'implementer' }
        : kind === 'person'
          ? { id: '', kind, back: steps.find((s) => s.kind === 'agent')?.id ?? '' }
          : { id: '', kind }
    const publishAt = steps.findIndex((s) => s.kind === 'publish')
    const next = [...steps]
    // A publish step stays last.
    next.splice(kind === 'publish' || publishAt < 0 ? next.length : publishAt, 0, step)
    onChange(withIds(next))
  }
  const hasPublish = steps.some((s) => s.kind === 'publish')

  return (
    <div>
      <ol className="space-y-1.5">
        {steps.map((step, i) => {
          const earlier = steps.slice(0, i).filter((s) => s.kind === 'agent')
          const split = earlier.find((s) => s.result === 'parts')
          const otherSplit = steps.some((s, j) => j !== i && s.result === 'parts')
          return (
            <li key={step.id || i} className="rounded border border-line2/60 px-2 py-1.5">
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="w-4 text-[11px] text-muted">{i + 1}</span>
                <span className="text-[12px] font-medium">{t(`flows.kind.${step.kind}`)}</span>
                {step.kind === 'agent' && (
                  <>
                    <SlotInput
                      value={step.slot ?? ''}
                      members={members}
                      byPlan={!!split && !step.result}
                      onChange={(slot) => update(i, { slot })}
                    />
                    <Select size="sm" value={step.access ?? 'change'} onChange={(v) => update(i, { access: v as FlowStep['access'] })}>
                      <option value="change">{t('flows.access.change')}</option>
                      <option value="read">{t('flows.access.read')}</option>
                    </Select>
                    <Select
                      size="sm"
                      value={step.result || 'free'}
                      onChange={(v) => {
                        const result = v === 'free' ? '' : (v as FlowStep['result'])
                        const slot = step.slot || (result === 'verdict' ? 'reviewer' : result ? 'lead' : '')
                        update(i, {
                          result,
                          slot,
                          ...(result === 'parts' ? { labels: TASK_LABELS, ends: ['investigate'], access: 'read' as const } : {}),
                          ...(result === 'gather' || result === 'verdict' ? { access: 'read' as const } : {}),
                        })
                      }}
                    >
                      <option value="free">{t('flows.result.free')}</option>
                      <option value="verdict">{t('flows.result.verdict')}</option>
                      {(!otherSplit || step.result === 'parts') && <option value="parts">{t('flows.result.parts')}</option>}
                      {(split || step.result === 'gather') && <option value="gather">{t('flows.result.gather')}</option>}
                    </Select>
                  </>
                )}
                {(step.kind === 'person' || step.result === 'verdict') && (
                  <label className="flex items-center gap-1 text-[11px] text-muted">
                    {t('flows.backTo')}
                    <Select size="sm" value={step.back ?? ''} onChange={(v) => update(i, { back: v })}>
                      {step.kind !== 'person' && <option value="">{t('flows.backLastChange')}</option>}
                      {earlier.map((s) => (
                        <option key={s.id} value={s.id}>
                          {steps.indexOf(s) + 1}. {slotName(s.slot ?? '')}
                        </option>
                      ))}
                    </Select>
                  </label>
                )}
                {step.result === 'verdict' && (
                  <label className="flex items-center gap-1 text-[11px] text-muted">
                    {t('flows.rounds')}
                    <Input
                      type="number"
                      min={1}
                      max={5}
                      className="h-7 w-14 text-[11.5px]"
                      value={step.rounds || 3}
                      onChange={(e) => update(i, { rounds: Number(e.target.value) })}
                    />
                  </label>
                )}
                {step.kind === 'publish' && (
                  <>
                    <label className="flex items-center gap-1 text-[11.5px]">
                      <input type="checkbox" checked={!!step.pullRequest} onChange={(e) => update(i, { pullRequest: e.target.checked })} />
                      {t('flows.pullRequest')}
                    </label>
                    <label className="flex items-center gap-1 text-[11.5px]">
                      <input type="checkbox" checked={!!step.comment} onChange={(e) => update(i, { comment: e.target.checked })} />
                      {t('flows.comment')}
                    </label>
                  </>
                )}
                <span className="ml-auto flex items-center gap-1">
                  {split &&
                    (split.labels ?? []).map((label) => (
                      <button
                        key={label}
                        type="button"
                        title={t('flows.whenHint')}
                        onClick={() => {
                          const when = step.when ?? []
                          update(i, { when: when.includes(label) ? when.filter((l) => l !== label) : [...when, label] })
                        }}
                        className={`rounded px-1.5 py-0.5 text-[10.5px] ${
                          step.when?.includes(label) ? 'bg-accent2/15 text-accent2' : 'text-muted/70 hover:text-fg'
                        }`}
                      >
                        {labelName(label)}
                      </button>
                    ))}
                  <Button size="sm" variant="ghost" disabled={i === 0} onClick={() => move(i, -1)} aria-label={t('groupFlow.up')}>
                    <ArrowUp className="h-3 w-3" />
                  </Button>
                  <Button size="sm" variant="ghost" disabled={i === steps.length - 1} onClick={() => move(i, 1)} aria-label={t('groupFlow.down')}>
                    <ArrowDown className="h-3 w-3" />
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => onChange(steps.filter((_, j) => j !== i))} aria-label={t('common.remove')}>
                    <Trash2 className="h-3 w-3" />
                  </Button>
                </span>
              </div>
              {step.kind === 'agent' && step.result !== 'parts' && step.result !== 'gather' && (
                <Textarea
                  className="mt-1.5 min-h-[44px] text-[11.5px]"
                  rows={2}
                  value={step.ask ?? ''}
                  placeholder={t(step.result === 'verdict' ? 'flows.askVerdict' : 'flows.askFree')}
                  onChange={(e) => update(i, { ask: e.target.value })}
                />
              )}
              {step.result === 'parts' && <p className="mt-1 text-[10.5px] text-muted/70">{t('flows.partsHint')}</p>}
              {step.kind === 'publish' && !step.pullRequest && (
                <p className="mt-1 text-[10.5px] text-muted/70">{t('flows.pullRequestHint')}</p>
              )}
            </li>
          )
        })}
      </ol>
      <p className="mt-1 text-[10.5px] text-muted/70">{t('flows.slotHintGroup')}</p>
      <div className="mt-2 flex flex-wrap items-center gap-1">
        <Button size="sm" variant="ghost" onClick={() => add('agent')}>
          <Plus className="h-3.5 w-3.5" /> {t('flows.addAgent')}
        </Button>
        <Button size="sm" variant="ghost" disabled={!steps.some((s) => s.kind === 'agent')} onClick={() => add('person')}>
          <Plus className="h-3.5 w-3.5" /> {t('flows.addPerson')}
        </Button>
        {!hasPublish && (
          <Button size="sm" variant="ghost" onClick={() => add('publish')}>
            <Plus className="h-3.5 w-3.5" /> {t('flows.addPublish')}
          </Button>
        )}
      </div>
    </div>
  )
}

/** Picks who takes a step: a built-in role, a member, or the parts of a split. */
function SlotInput({
  value,
  onChange,
  members,
  byPlan,
}: {
  value: string
  onChange: (slot: string) => void
  members: string[]
  byPlan: boolean
}) {
  const { t } = useI18n()
  const slotName = useSlotName()
  return (
    <Select size="sm" value={value} aria-label={t('flows.slot')} onChange={onChange}>
      {byPlan && <option value="">{t('flows.slotParts')}</option>}
      {[...BUILT_IN_SLOTS, ...members].map((id) => (
        <option key={id} value={id}>
          {slotName(id)}
        </option>
      ))}
    </Select>
  )
}

/** Gives new steps ids, so a person or a verdict can name them. */
function withIds(steps: FlowStep[]): FlowStep[] {
  const used = new Set(steps.map((s) => s.id).filter(Boolean))
  return steps.map((s, i) => {
    if (s.id) return s
    let n = i + 1
    while (used.has(`${s.kind}-${n}`)) n++
    const id = `${s.kind}-${n}`
    used.add(id)
    return { ...s, id }
  })
}

/** Drops fields the step does not use, so the plane does not reject them. */
function clean(step: FlowStep): FlowStep {
  const out: FlowStep = { ...step }
  if (out.kind !== 'agent') {
    delete out.slot
    delete out.ask
    delete out.access
    delete out.result
  }
  if (out.access === 'change') delete out.access
  if (!out.ask) delete out.ask
  if (out.result !== 'verdict') delete out.rounds
  if (out.result !== 'parts') {
    delete out.labels
    delete out.ends
  }
  if (!out.when?.length) delete out.when
  if (out.kind !== 'person' && out.result !== 'verdict') delete out.back
  if (!out.back) delete out.back
  if (out.kind !== 'publish') {
    delete out.pullRequest
    delete out.comment
  }
  if (!out.pullRequest) delete out.pullRequest
  if (!out.comment) delete out.comment
  return out
}
