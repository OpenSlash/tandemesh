import { useEffect, useState } from 'react'
import { ArrowDown, ArrowUp, Check, Loader2, Plus, Trash2 } from 'lucide-react'
import { useQuery } from '@tanstack/react-query'
import { api, type FlowStep } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Select } from './ui/select'
import { Textarea } from './ui/textarea'
import { AgentName, AgentSelect } from './agent-name'

/** Slots with a name in every language; any other name shows as written. */
const BUILT_IN_SLOTS = ['implementer', 'reviewer', 'lead']

/** A slot's name for people: translated when built in, as written otherwise. */
export function useSlotName() {
  const { t } = useI18n()
  return (slot: string) => (BUILT_IN_SLOTS.includes(slot) ? t(`roles.${slot}`) : slot)
}

/** The name a template or step shows: translated for templates, as saved otherwise. */
export function useFlowName() {
  const { t } = useI18n()
  return (flow: { id: string; name: string }) => {
    const key = `flows.template.${flow.id}`
    const name = t(key)
    return name === key ? flow.name : name
  }
}

/** Edits a flow's steps. The plane checks every save. */
export function FlowStepsEditor({ steps, onChange }: { steps: FlowStep[]; onChange: (steps: FlowStep[]) => void }) {
  const { t } = useI18n()
  const slotName = useSlotName()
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
          return (
            <li key={step.id || i} className="rounded border border-line2/60 px-2 py-1.5">
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="w-4 text-[11px] text-muted">{i + 1}</span>
                <span className="text-[12px] font-medium">{t(`flows.kind.${step.kind}`)}</span>
                {step.kind === 'agent' && (
                  <>
                    <SlotInput value={step.slot ?? ''} onChange={(slot) => update(i, { slot })} />
                    <Select size="sm" value={step.access ?? 'change'} onChange={(v) => update(i, { access: v as FlowStep['access'] })}>
                      <option value="change">{t('flows.access.change')}</option>
                      <option value="read">{t('flows.access.read')}</option>
                    </Select>
                    {step.result === 'parts' || step.result === 'gather' ? (
                      <span className="text-[11px] text-muted">{t(`flows.result.${step.result}`)}</span>
                    ) : (
                      <Select size="sm" value={step.result || 'free'} onChange={(v) => update(i, { result: v === 'free' ? '' : (v as FlowStep['result']) })}>
                        <option value="free">{t('flows.result.free')}</option>
                        <option value="verdict">{t('flows.result.verdict')}</option>
                      </Select>
                    )}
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
              {step.kind === 'publish' && !step.pullRequest && (
                <p className="mt-1 text-[10.5px] text-muted/70">{t('flows.pullRequestHint')}</p>
              )}
            </li>
          )
        })}
      </ol>
      <p className="mt-1 text-[10.5px] text-muted/70">{t('flows.slotHint')}</p>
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

/** Picks a built-in slot, or takes a name of the person's own. */
function SlotInput({ value, onChange }: { value: string; onChange: (slot: string) => void }) {
  const { t } = useI18n()
  const slotName = useSlotName()
  const [custom, setCustom] = useState(!!value && !BUILT_IN_SLOTS.includes(value))
  return (
    <>
      <Select
        size="sm"
        value={custom ? '' : value}
        aria-label={t('flows.slot')}
        onChange={(v) => {
          setCustom(v === '')
          onChange(v === '' ? '' : v)
        }}
      >
        {BUILT_IN_SLOTS.map((s) => (
          <option key={s} value={s}>
            {slotName(s)}
          </option>
        ))}
        <option value="">{t('flows.slotCustom')}</option>
      </Select>
      {custom && (
        <Input
          className="h-7 w-32 text-[11.5px]"
          value={value}
          placeholder={t('flows.slot')}
          aria-label={t('flows.slot')}
          onChange={(e) => onChange(e.target.value.trim())}
        />
      )}
    </>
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

/** A flow's steps in a line: who takes each, and how far a run has come. */
export function FlowLine({
  steps,
  slots,
  current,
  running,
  finished,
}: {
  steps: FlowStep[]
  slots?: Record<string, string>
  current?: number
  running?: boolean
  finished?: boolean
}) {
  const { t } = useI18n()
  const slotName = useSlotName()
  return (
    <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
      {steps.map((step, i) => {
        const done = finished || (current !== undefined && i < current)
        const active = running && i === current
        return (
          <span key={step.id || i} className="flex items-center gap-1.5">
            {i > 0 && <span className="h-px w-4 bg-line2" />}
            <span className={`flex items-center gap-1 ${active ? 'text-accent2' : done || current === undefined ? 'text-fg' : 'text-muted/60'}`}>
              {active ? <Loader2 className="h-3 w-3 animate-spin" /> : done ? <Check className="h-3 w-3" /> : null}
              {step.kind === 'agent' ? (
                <>
                  {step.slot ? slotName(step.slot) : t('flows.slotParts')}
                  {slots?.[step.slot ?? ''] && (
                    <>
                      {' · '}
                      <AgentName id={slots[step.slot ?? '']} />
                    </>
                  )}
                  {step.result === 'verdict' && <span className="text-muted">({t('flows.result.verdict')})</span>}
                </>
              ) : step.kind === 'publish' ? (
                step.pullRequest ? t('flows.publishPullRequest') : step.comment ? t('flows.publishComment') : t('flows.publishKeep')
              ) : (
                t('flows.kind.person')
              )}
            </span>
          </span>
        )
      })}
    </div>
  )
}

/** Keeps edits apart from the saved flow, reloading only when that changes. */
export function useFlowDraft(saved: FlowStep[] | undefined) {
  const key = saved ? JSON.stringify(saved) : ''
  const [steps, setSteps] = useState<FlowStep[]>([])
  useEffect(() => {
    if (key) setSteps(JSON.parse(key) as FlowStep[])
  }, [key])
  return { steps, setSteps, dirty: key !== '' && JSON.stringify(steps) !== key }
}

/**
 * Picks how an agent takes a task: alone as before, or through a flow, with
 * an agent for each slot the agent does not fill itself.
 */
export function FlowPicker({
  workspaceId,
  agentId,
  agentIds,
  flowId,
  onFlow,
  slots,
  onSlots,
}: {
  workspaceId: string
  agentId: string
  agentIds: string[]
  flowId: string
  onFlow: (id: string) => void
  slots: Record<string, string>
  onSlots: (slots: Record<string, string>) => void
}) {
  const { t } = useI18n()
  const flowName = useFlowName()
  const slotName = useSlotName()
  const { data: templates } = useQuery({ queryKey: ['flow-templates'], queryFn: api.flowTemplates })
  const { data: saved } = useQuery({ queryKey: ['flows', workspaceId], queryFn: () => api.flows(workspaceId), enabled: !!workspaceId })
  const flows = [...(templates?.items ?? []), ...(saved?.items ?? [])]
  const chosen = flows.find((f) => f.id === flowId)
  const others = [...new Set((chosen?.steps ?? []).filter((s) => s.kind === 'agent' && s.slot && s.slot !== 'implementer').map((s) => s.slot!))]
  return (
    <>
      <label className="text-[12px] text-muted">
        {t('task.flow')}
        <Select className="mt-1" value={flowId} onChange={onFlow}>
          <option value="">{t('task.flowNone')}</option>
          <optgroup label={t('flows.templates')}>
            {(templates?.items ?? []).map((f) => (
              <option key={f.id} value={f.id}>
                {flowName(f)}
              </option>
            ))}
          </optgroup>
          {(saved?.items.length ?? 0) > 0 && (
            <optgroup label={t('flows.saved')}>
              {saved!.items.map((f) => (
                <option key={f.id} value={f.id}>
                  {f.name}
                </option>
              ))}
            </optgroup>
          )}
        </Select>
      </label>
      {chosen && <FlowLine steps={chosen.steps} />}
      {others.map((slot) => (
        <label key={slot} className="text-[12px] text-muted">
          {t('task.slotAgent', { slot: slotName(slot) })}
          <AgentSelect
            className="mt-1"
            ids={agentIds}
            value={slots[slot] || agentId}
            onChange={(id) => onSlots({ ...slots, [slot]: id })}
          />
        </label>
      ))}
      {others.some((slot) => (slots[slot] || agentId) === agentId) && <p className="text-[11px] text-muted">{t('task.slotSameAgent')}</p>}
    </>
  )
}
