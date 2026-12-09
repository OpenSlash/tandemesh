import { useState } from 'react'
import type { GroupStep, GroupTaskKind } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'

const W = 116
const H = 54
const GAP = 26
const PAD = 8
const LOOP = 34
const TASK_KINDS: GroupTaskKind[] = ['investigate', 'bug', 'feature']

type View = GroupTaskKind | 'all'

const runsFor = (step: GroupStep, kind: View) => kind === 'all' || !step.when?.length || step.when.includes(kind)

/**
 * The work step a review sends back to: the last work step before it that
 * runs for the kind. For all kinds, one that shares a kind with the review.
 */
function reworkTarget(steps: GroupStep[], review: number, kind: View): number {
  for (let i = review - 1; i >= 0; i--) {
    const step = steps[i]
    if (step.kind !== 'work') continue
    if (kind !== 'all') {
      if (runsFor(step, kind)) return i
      continue
    }
    const mine = steps[review].when ?? []
    if (!step.when?.length || !mine.length || step.when.some((k) => mine.includes(k))) return i
  }
  return -1
}

/**
 * Draws a group's flow as a chain: steps left to right, task kinds on the
 * steps limited to them, and each review's way back to its work step.
 * With progress it marks the current and finished steps.
 */
export function GroupFlowGraph({
  steps,
  nameOf,
  kind,
  current,
  finished,
}: {
  steps: GroupStep[]
  nameOf: (agentId: string) => string
  /** A fixed task kind (a run's); without it the viewer can switch kinds. */
  kind?: GroupTaskKind
  current?: number
  finished?: boolean
}) {
  const { t } = useI18n()
  const [picked, setPicked] = useState<View>('all')
  const view: View = kind ?? picked
  if (steps.length === 0) return null
  const loops = steps
    .map((step, i) => ({ step, i, to: step.kind === 'review' ? reworkTarget(steps, i, view) : -1 }))
    .filter((l) => l.to >= 0 && runsFor(l.step, view))
  const width = PAD * 2 + steps.length * W + (steps.length - 1) * GAP
  const height = PAD * 2 + H + (loops.length > 0 ? LOOP + 10 : 0)
  const x = (i: number) => PAD + i * (W + GAP)
  const owner = (step: GroupStep) =>
    step.agentId ? nameOf(step.agentId) : t(`groupFlow.owner.${step.kind}`)
  const clip = (text: string, max: number) => (text.length > max ? text.slice(0, max - 1) + '…' : text)

  return (
    <div className="rounded border border-line2 bg-panel/20">
      {!kind && (
        <div className="flex items-center gap-1 border-b border-line2 px-2 py-1 text-[10.5px]">
          {(['all', ...TASK_KINDS] as View[]).map((k) => (
            <button
              key={k}
              type="button"
              onClick={() => setPicked(k)}
              className={cn('rounded px-1.5 py-0.5', picked === k ? 'bg-accent2/15 text-accent2' : 'text-muted hover:text-fg')}
            >
              {t(`groupFlow.kind.${k}`)}
            </button>
          ))}
        </div>
      )}
      <div className="overflow-x-auto p-1">
        <svg width={width} height={height} role="img" aria-label={t('groupFlow.title')}>
          <defs>
            <marker id="gf-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto">
              <path d="M0,0 L8,4 L0,8 z" className="fill-line2" />
            </marker>
            <marker id="gf-back" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto">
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
              markerEnd="url(#gf-arrow)"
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
                  markerEnd="url(#gf-back)"
                />
                <text x={(from + target) / 2} y={depth + 4} textAnchor="middle" className="fill-warn text-[9.5px]">
                  {t('groupFlow.roundsAtMost', { rounds: step.maxRounds || 3 })}
                </text>
              </g>
            )
          })}
          {steps.map((step, i) => {
            const active = current === i && !finished
            const done = finished || (current !== undefined && i < current)
            const skipped = !runsFor(step, view)
            return (
              <g key={step.id ?? i} opacity={skipped ? 0.3 : 1}>
                <rect
                  x={x(i)}
                  y={PAD}
                  width={W}
                  height={H}
                  rx={6}
                  strokeWidth={active ? 1.5 : 1}
                  className={cn(
                    active ? 'fill-accent2/10 stroke-accent2' : done ? 'fill-ok/10 stroke-ok' : 'fill-panel stroke-line2',
                    step.kind === 'confirm' && !active && !done && 'stroke-warn',
                  )}
                  strokeDasharray={step.kind === 'confirm' ? '3 2' : undefined}
                />
                <text x={x(i) + 8} y={PAD + 16} className="fill-fg text-[11px] font-medium">
                  {done && !active ? '✓ ' : ''}
                  {t(`groupRun.phase.${step.kind}`)}
                </text>
                <text x={x(i) + 8} y={PAD + 31} className="fill-muted text-[10px]">
                  {clip(owner(step), 11)}
                </text>
                {step.when?.length ? (
                  <text x={x(i) + 8} y={PAD + 46} className="fill-accent2 text-[9.5px]">
                    {clip(step.when.map((k) => t(`groupFlow.kind.${k}`)).join(' · '), 16)}
                  </text>
                ) : null}
              </g>
            )
          })}
        </svg>
      </div>
    </div>
  )
}
