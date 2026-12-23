/** Which terminal shows below which, by id. */
export type Splits = Record<string, string>

/** Reads what this device remembers; an earlier version kept one bare id. */
export function readSplits(raw: string | null): Splits {
  try {
    const value: unknown = JSON.parse(raw ?? '')
    return value && typeof value === 'object' && !Array.isArray(value) ? (value as Splits) : {}
  } catch {
    return {}
  }
}

/** Pairs a terminal with another, or with '' parts them, and forgets those that are gone. */
export function withSplit(splits: Splits, id: string, other: string, open: string[]): Splits {
  const known = new Set([...open, id, other])
  const next = Object.fromEntries(Object.entries(splits).filter(([a, b]) => known.has(a) && known.has(b)))
  if (other && other !== id) next[id] = other
  else delete next[id]
  return next
}
