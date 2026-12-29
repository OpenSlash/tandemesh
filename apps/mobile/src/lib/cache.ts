import { Platform } from 'react-native'

/**
 * What the plane last answered, kept on the phone so pages open at once and can be read
 * while the plane is away. The plane stays the record: this is only ever shown until it
 * answers, and nothing done offline waits here to be sent.
 */

const PREFIX = 'tandemesh.cache.'
const WRITE_DELAY_MS = 2000
// An answer that has not changed is written again only after this, for its time.
const RESTAMP_MS = 60_000
/** In characters; Android's store holds 6 MB in all and about 2 MB in one row. */
export const MAX_TOTAL = 3_000_000
export const MAX_ENTRY = 400_000

// Lists, tasks, runs, chats, agents and machines. Diffs, files, terminals and Direct are
// left out: they are large, or say little without the machine they come from.
const KEPT = [
  /^\/workspaces$/,
  /^\/me$/,
  /^\/tasks(\?|$)/,
  /^\/tasks\/inbox\/counts/,
  /^\/tasks\/[^/?]+(\/(activity|platform-comments|commits|notes|pull-requests))?(\?|$)/,
  /^\/runs(\?|$)/,
  /^\/runs\/[^/?]+(\/(transcript|timeline))?(\?|$)/,
  /^\/sessions(\?|$)/,
  /^\/sessions\/[^/?]+(\/(messages|questions))?(\?|$)/,
  /^\/approvals\/[^/?]+$/,
  /^\/attention(\?|$)/,
  /^\/notifications(\?|$)/,
  /^\/(agents|groups|machines)(\?|$)/,
  /^\/groups\/[^/?]+$/,
]

interface Entry {
  at: number
  text: string
}

interface Storage {
  getAllKeys(): Promise<readonly string[]>
  multiGet(keys: readonly string[]): Promise<readonly (readonly [string, string | null])[]>
  setItem(key: string, value: string): Promise<void>
  multiRemove(keys: readonly string[]): Promise<void>
}

function storage(): Storage {
  // Loaded lazily, as in preferences.ts: each platform has its own package.
  return (Platform.OS as string) === 'harmony'
    ? require('@react-native-ohos/async-storage').default
    : require('@react-native-async-storage/async-storage').default
}

// All of it is in memory, so a page can be drawn without waiting on the disk.
const entries = new Map<string, Entry>()
const dirty = new Set<string>()
let timer: ReturnType<typeof setTimeout> | null = null
// Goes up when the cache is emptied: an answer asked for before must not come back into it.
let generation = 0
// Writes and removals in the order they were asked for.
let disk: Promise<void> = Promise.resolve()

function later(work: () => Promise<void>) {
  // The cache is a convenience; a full or broken store must not reach the pages.
  disk = disk.then(work).catch(() => undefined)
  return disk
}

export function isKept(path: string): boolean {
  const rest = path.replace(/^\/api\/v1/, '')
  return KEPT.some((pattern) => pattern.test(rest))
}

export function cacheGeneration(): number {
  return generation
}

/** Reads what an earlier launch kept. */
export async function loadCache(): Promise<void> {
  const started = generation
  await later(async () => {
    const keys = (await storage().getAllKeys()).filter((key) => key.startsWith(PREFIX))
    for (const [key, value] of await storage().multiGet(keys)) {
      if (!value || started !== generation) continue
      const path = key.slice(PREFIX.length)
      try {
        const entry = JSON.parse(value) as Entry
        if (typeof entry.at === 'number' && typeof entry.text === 'string' && !entries.has(path)) entries.set(path, entry)
      } catch {
        // Cut off while it was written; the plane's next answer replaces it.
      }
    }
  })
}

export function remember(path: string, text: string, asked: number) {
  if (asked !== generation) return
  const known = entries.get(path)
  const now = Date.now()
  if (known?.text === text && now - known.at < RESTAMP_MS) return
  if (text.length > MAX_ENTRY) {
    // An older, smaller answer would now be wrong.
    if (known) forget([path])
    return
  }
  entries.set(path, { at: now, text })
  dirty.add(path)
  trim()
  timer ??= setTimeout(() => {
    timer = null
    flush()
  }, WRITE_DELAY_MS)
}

/** What the plane last answered for a path, and when. */
export function recall<T>(path: string): { at: number; value: T } | undefined {
  const entry = entries.get(path)
  return entry && { at: entry.at, value: JSON.parse(entry.text) as T }
}

/** Empties it, when the phone is no longer paired with the plane it came from. */
export async function clearCache(): Promise<void> {
  generation += 1
  entries.clear()
  dirty.clear()
  await later(async () => {
    const keys = (await storage().getAllKeys()).filter((key) => key.startsWith(PREFIX))
    if (keys.length) await storage().multiRemove(keys)
  })
}

function trim() {
  let total = 0
  for (const entry of entries.values()) total += entry.text.length
  if (total <= MAX_TOTAL) return
  const gone: string[] = []
  for (const [path, entry] of [...entries].sort((a, b) => a[1].at - b[1].at)) {
    if (total <= MAX_TOTAL) break
    total -= entry.text.length
    gone.push(path)
  }
  forget(gone)
}

function forget(paths: string[]) {
  for (const path of paths) {
    entries.delete(path)
    dirty.delete(path)
  }
  void later(() => storage().multiRemove(paths.map((path) => PREFIX + path)))
}

function flush() {
  const paths = [...dirty]
  dirty.clear()
  for (const path of paths) {
    void later(async () => {
      const entry = entries.get(path)
      if (entry) await storage().setItem(PREFIX + path, JSON.stringify(entry))
    })
  }
}
