interface StreamEvent {
  type: string
  runId?: string
  payload?: Record<string, unknown>
}

// Agents stream a reply as many agent.message chunks; join adjacent chunks of
// the same run and message so a timeline shows one message instead of one token
// per row. Non-chunk messages (e.g. "prompt finished") stay separate.
export function mergeMessageChunks<T extends StreamEvent>(items: T[]): T[] {
  const out: T[] = []
  for (const item of items) {
    const last = out[out.length - 1]
    if (
      item.type === 'agent.message' &&
      last?.type === 'agent.message' &&
      last.runId === item.runId &&
      last.payload?.chunk === true &&
      item.payload?.chunk === true &&
      last.payload?.messageId === item.payload?.messageId &&
      (last.payload?.role ?? '') === (item.payload?.role ?? '')
    ) {
      const text = String(last.payload?.text ?? '') + String(item.payload?.text ?? '')
      out[out.length - 1] = { ...last, payload: { ...last.payload, text } }
      continue
    }
    out.push(item)
  }
  return out
}
