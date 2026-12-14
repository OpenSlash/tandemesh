import type { FlowStep } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { useAgentName } from '../lib/agent-label'
import { useLabelName, useSlotName } from './flow-editor'

const W = 124
const H = 54
const GAP = 26
const PAD = 8
const LOOP = 34

/** The step a verdict or a person sends the flow back to, or -1. */
function backTarget(steps: FlowStep[], i: number): number {
  const step = steps[i]
  if (step.back) return steps.findIndex((s) => s.id === step.back)
  if (step.result !== 'verdict') return -1
  for (let j = i - 1; j >= 0; j--) {
    if (steps[j].kind === 'agent' && steps[j].access !== 'read') return j
  }
  return -1
}

/**
 * Draws a flow as a chain: steps left to right, who takes each, and every
 * way back a verdict or a person can send it. With progress it marks the
 * current and finished steps.
 */
export function FlowGraph({
  steps,
  slots,
  current,
  finished,
}: {
  steps: FlowStep[]
  /** The agent filling each slot, for a run. */
  slots?: Record<string, string>
  current?: number
  finished?: boolean
}) {
  const { t } = useI18n()
  const slotName = useSlotName()
  const agentName = useAgentName()
  const labelName = useLabelName()
  if (steps.length === 0) return null
  const loops = steps.map((step, i) => ({ step, i, to: backTarget(steps, i) })).filter((l) => l.to >= 0 && l.to < l.i)
  const width = PAD * 2 + steps.length * W + (steps.length - 1) * GAP
  const height = PAD * 2 + H + (loops.length > 0 ? LOOP + 10 : 0)
  const x = (i: number) => PAD + i * (W + GAP)
  const clip = (text: string, max: number) => (text.length > max ? text.slice(0, max - 1) + '…' : text)
  const title = (step: FlowStep) =>
    step.kind === 'agent' ? slotName(step.slot ?? '') || t('flows.slotParts') : t(`flows.kind.${step.kind}`)
  const detail = (step: FlowStep) => {
    if (step.kind === 'person') return t('flows.personDetail')
    if (step.kind === 'publish')
      return step.pullRequest ? t('flows.publishPullRequest') : step.comment ? t('flows.publishComment') : t('flows.publishKeep')
    const who = step.slot && slots?.[step.slot] ? agentName(slots[step.slot]) : ''
    const what = step.result ? t(`flows.result.${step.result}`) : step.access === 'read' ? t('flows.access.read') : t('flows.access.change')
    return who ? `${who} · ${what}` : what
  }

  return (
    <div className="overflow-x-auto rounded border border-line2 bg-panel/20 p-1">
      <svg width={width} height={height} role="img" aria-label={t('task.flow')}>
        <defs>
          <marker id="fg-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto">
            <path d="M0,0 L8,4 L0,8 z" className="fill-line2" />
          </marker>
          <marker id="fg-back" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto">
            <path d="M0,0 L8,4 L0,8 z" className="fill-warn" />
          </marker>
        </defs>
        {steps.slice(1).map((_, i) => (
          <line
            key={`edge-${i}`}
            x1={x(i) + W}
            y1={PAD + H / 2}
            x2={x(i + 1) - 2}
            y2={PAD + H / 2}
            className="stroke-line2"
            strokeWidth={1}
            markerEnd="url(#fg-arrow)"
          />
        ))}
        {loops.map(({ step, i, to }, n) => {
          const from = x(i) + W / 2
          const target = x(to) + W / 2
          const top = PAD + H
          const depth = top + LOOP - (loops.length > 1 ? n * 8 : 0)
          return (
            <g key={`loop-${i}`}>
              <path
                d={`M${from},${top} C${from},${depth} ${target},${depth} ${target},${top + 2}`}
                fill="none"
                className="stroke-warn"
                strokeWidth={1}
                strokeDasharray="4 3"
                markerEnd="url(#fg-back)"
              />
              <text x={(from + target) / 2} y={depth + 4} textAnchor="middle" className="fill-warn text-[9.5px]">
                {step.kind === 'person' ? t('flows.personBack') : t('groupFlow.roundsAtMost', { rounds: step.rounds || 3 })}
              </text>
            </g>
          )
        })}
        {steps.map((step, i) => {
          const active = current === i && !finished
          const done = finished || (current !== undefined && i < current)
          const dashed = step.kind !== 'agent'
          return (
            <g key={step.id || i}>
              <rect
                x={x(i)}
                y={PAD}
                width={W}
                height={H}
                rx={6}
                strokeWidth={active ? 1.5 : 1}
                strokeDasharray={dashed ? '3 2' : undefined}
                className={cn(
                  active ? 'fill-accent2/10 stroke-accent2' : done ? 'fill-ok/10 stroke-ok' : 'fill-panel stroke-line2',
                  step.kind === 'person' && !active && !done && 'stroke-warn',
                )}
              />
              <text x={x(i) + 8} y={PAD + 18} className="fill-fg text-[11px] font-medium">
                {done && !active ? '✓ ' : ''}
                {clip(title(step), 14)}
              </text>
              <text x={x(i) + 8} y={PAD + 36} className="fill-muted text-[10px]">
                {clip(detail(step), 18)}
              </text>
              {step.when?.length ? (
                <text x={x(i) + 8} y={PAD + 49} className="fill-accent2 text-[9.5px]">
                  {clip(step.when.map(labelName).join(' · '), 18)}
                </text>
              ) : null}
            </g>
          )
        })}
      </svg>
    </div>
  )
}
