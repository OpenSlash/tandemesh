import { useEffect, useRef, useState } from 'react'
import type { RunEvent } from './api'
import { planSteps, type PlanStep } from './transcript'

export interface TranscriptBlock {
  kind: string
  text: string
  tsMs: number
  seq: number
  /** The steps of a plan. */
  steps?: PlanStep[]
}

// blockOf mirrors the plane's transcript: what one event adds to the read.
function blockOf(ev: RunEvent): TranscriptBlock | null {
  const p = ev.payload ?? {}
  const ts = Date.parse(ev.ts) || 0
  switch (ev.type) {
    case 'agent.message':
    case 'agent.message.complete': {
      const text = typeof p.text === 'string' ? p.text : ''
      if (!text || text.startsWith('prompt finished:')) return null
      let kind = p.role === 'thought' ? 'thought' : 'message'
      if (p.chunk === true && kind === 'message') kind = 'message.chunk'
      return { kind, text, tsMs: ts, seq: ev.seq }
    }
    case 'tool.call': {
      const text = [p.name, p.args].filter((v) => typeof v === 'string' && v).join(' ')
      return { kind: 'tool', text, tsMs: ts, seq: ev.seq }
    }
    case 'agent.plan': {
      const steps = planSteps(p)
      return steps.length ? { kind: 'plan', text: '', tsMs: ts, seq: ev.seq, steps } : null
    }
    default:
      return null
  }
}

/**
 * The transcript of a run as it happens, read from its event stream instead
 * of polled, so the agent's words arrive as it writes them.
 */
export function useLiveTranscript(runId: string, enabled: boolean): TranscriptBlock[] | undefined {
  const [blocks, setBlocks] = useState<TranscriptBlock[]>()
  useEffect(() => {
    // What was streamed stays until the caller has the finished transcript.
    if (!enabled) return
    const all: TranscriptBlock[] = []
    let last = 0
    let timer: number | undefined
    const flush = () => {
      timer = undefined
      setBlocks([...all])
    }
    const es = new EventSource(`/api/v1/runs/${runId}/events?after=0`)
    es.onmessage = (e) => {
      try {
        const ev = JSON.parse(e.data) as RunEvent
        // A reconnect starts over from the first event.
        if (ev.seq <= last) return
        last = ev.seq
        const block = blockOf(ev)
        if (!block) return
        const tail = all[all.length - 1]
        // Each plan is whole and replaces the one before.
        const plan = block.kind === 'plan' ? all.findIndex((b) => b.kind === 'plan') : -1
        const joins = (k: string) => (k === 'message.chunk' ? 'message' : k)
        if (plan >= 0) {
          all[plan] = block
        } else if (tail && joins(tail.kind) === joins(block.kind) && block.kind !== 'tool' && block.kind !== 'plan') {
          all[all.length - 1] = { ...tail, text: tail.text + block.text }
        } else {
          all.push(block)
        }
        timer ??= window.setTimeout(flush, 50)
      } catch {
        /* ignore malformed frames */
      }
    }
    es.addEventListener('end', () => es.close())
    return () => {
      es.close()
      window.clearTimeout(timer)
    }
  }, [runId, enabled])
  return blocks
}

/**
 * Text revealed a few characters a frame, catching up faster the further it
 * falls behind, so streamed words type out instead of landing in blocks.
 * Text that was there when it first rendered shows at once.
 */
export function useTypewriter(text: string, active: boolean): string {
  const [shown, setShown] = useState(text.length)
  const target = useRef(text.length)
  target.current = text.length
  useEffect(() => {
    if (!active) return
    let frame = 0
    const step = () => {
      setShown((n) => {
        const behind = target.current - n
        if (behind <= 0) return Math.min(n, target.current)
        return n + Math.max(1, Math.ceil(behind / 12))
      })
      frame = requestAnimationFrame(step)
    }
    frame = requestAnimationFrame(step)
    return () => cancelAnimationFrame(frame)
  }, [active])
  return active ? text.slice(0, shown) : text
}
