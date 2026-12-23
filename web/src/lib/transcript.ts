import type { SessionMessage } from './api'
import { readActivity } from './directActivity.ts'

/** How a tool ended and what it printed. */
export type ToolOutcome = { status: string; output: string }

export type TranscriptEntry = {
  id: string
  role: 'user' | 'assistant' | 'system' | 'permission'
  kind: string
  text: string
  ts?: number
  runId?: string
  toolCallId?: string
  /** On a tool: how it ended, once it has. */
  result?: ToolOutcome
}

export type PlanStep = { text: string; status: 'pending' | 'started' | 'completed' }

// Streamed pieces of one reply or thought, merged into one entry.
const STREAMED = new Set(['message.chunk', 'thought'])

/**
 * A session's stored messages as entries to read: streamed pieces joined,
 * each run's plan brought up to date in place, and every result put on the
 * tool call it answers.
 */
export function transcriptEntries(messages: SessionMessage[]): TranscriptEntry[] {
  const out: TranscriptEntry[] = []
  const seen = new Set<string>()
  const calls = new Map<string, TranscriptEntry>()
  const plans = new Map<string, TranscriptEntry>()
  messages.forEach((m, i) => {
    if (m.id && seen.has(m.id)) return
    if (m.id) seen.add(m.id)
    const previous = out[out.length - 1]
    const kind = m.kind === 'thought' ? 'thinking' : m.kind
    if (STREAMED.has(m.kind) && previous && previous.runId === m.runId && previous.kind === kind && previous.role === m.role) {
      previous.text += m.text
      previous.ts = m.ts
      return
    }
    const callKey = m.toolCallId ? `${m.runId}/${m.toolCallId}` : ''
    if (m.kind === 'result') {
      const outcome = readOutcome(m.text)
      // Messages from before calls had ids: a result follows its call.
      const call = callKey ? calls.get(callKey) : previous?.kind === 'tool' && previous.runId === m.runId ? previous : undefined
      if (call) {
        // An update carries only what changed since the one before.
        call.result = { status: outcome.status || call.result?.status || '', output: outcome.output || call.result?.output || '' }
        return
      }
      // That some call or other ended well says nothing on its own.
      if (outcome.status === 'completed' && !outcome.output.trim()) return
    }
    // A shared session does not say which run a message is from.
    if (m.kind === 'plan' && m.runId) {
      const plan = plans.get(m.runId)
      if (plan) {
        plan.text = m.text
        return
      }
    }
    const entry: TranscriptEntry = {
      id: m.id ?? `${m.runId}-${i}`,
      role: m.role as TranscriptEntry['role'],
      kind,
      text: m.text,
      ts: m.ts,
      runId: m.runId,
      toolCallId: m.toolCallId,
    }
    if (m.kind === 'tool' && callKey) calls.set(callKey, entry)
    if (m.kind === 'plan' && m.runId) plans.set(m.runId, entry)
    out.push(entry)
  })
  return out
}

function readOutcome(text: string): ToolOutcome {
  const divider = text.indexOf(': ')
  return divider >= 0 ? { status: text.slice(0, divider), output: text.slice(divider + 2) } : { status: text, output: '' }
}

const MARKS: Record<string, PlanStep['status']> = { x: 'completed', '-': 'started', ' ': 'pending' }

/** The steps of a plan the plane wrote as a checklist; null for any other text. */
export function readPlan(text: string): PlanStep[] | null {
  const steps: PlanStep[] = []
  for (const line of text.split('\n')) {
    const match = /^- \[([x -])\] (.+)$/.exec(line)
    if (!match) return null
    steps.push({ status: MARKS[match[1]], text: match[2] })
  }
  return steps
}

/** The steps in an agent.plan event. */
export function planSteps(payload: Record<string, unknown> | undefined): PlanStep[] {
  const raw = Array.isArray(payload?.steps) ? (payload.steps as { text?: unknown; status?: unknown }[]) : []
  return raw
    .filter((step) => typeof step?.text === 'string' && step.text.trim())
    .map((step) => ({
      text: String(step.text),
      status: step.status === 'completed' ? 'completed' : step.status === 'in_progress' ? 'started' : 'pending',
    }))
}

/** Whether an entry is what the agent said, rather than what it did. */
export const isReply = (entry: TranscriptEntry) =>
  entry.role === 'assistant' && (entry.kind === 'text' || entry.kind.startsWith('message'))

// From this many tool calls in a row on, they fold into one line.
const FOLD = 3

/** Entries with long runs of tool calls, and the thoughts between them, put together. */
export function groupSteps(entries: TranscriptEntry[]): (TranscriptEntry | TranscriptEntry[])[] {
  const out: (TranscriptEntry | TranscriptEntry[])[] = []
  let run: TranscriptEntry[] = []
  const flush = () => {
    if (run.filter(isTool).length >= FOLD) out.push(run)
    else out.push(...run)
    run = []
  }
  for (const entry of entries) {
    if (isTool(entry) || entry.kind === 'thinking') run.push(entry)
    else {
      flush()
      out.push(entry)
    }
  }
  flush()
  return out
}

// A direct session reports tools and its plan alike as activity.
function isTool(entry: TranscriptEntry): boolean {
  if (entry.kind === 'tool') return true
  const activity = entry.kind === 'activity' ? readActivity(entry.text) : null
  return activity !== null && activity.kind !== 'plan'
}
