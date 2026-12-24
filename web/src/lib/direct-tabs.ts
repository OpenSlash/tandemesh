/** Reads the tabs this device had open; null when it never had any. */
export function readTabs(raw: string | null): string[] | null {
  try {
    const value: unknown = JSON.parse(raw ?? 'null')
    return Array.isArray(value) ? value.filter((key): key is string => typeof key === 'string') : null
  } catch {
    return null
  }
}

export const withTab = (tabs: string[], key: string) => (!key || tabs.includes(key) ? tabs : [...tabs, key])

/** The tab to show once one is closed: the next one, or the last. */
export function afterClosing(shown: string[], key: string): string {
  const at = shown.indexOf(key)
  if (at < 0) return ''
  return shown[at + 1] ?? shown[at - 1] ?? ''
}

// Each holds a socket, its scrollback and a GPU context, which browsers ration.
const MAX_ALIVE = 6

/** The terminals to keep built: those in view, then the latest used that are still open in a tab. */
export function keepAlive(recent: string[], shown: string[], open: Set<string>): string[] {
  const inView = [...new Set(shown.filter(Boolean))]
  return [...inView, ...recent.filter((id) => !inView.includes(id) && open.has(id))].slice(0, MAX_ALIVE)
}

/** How Direct shows what is open: a list at the left, or tabs above. Never both, as they hold the same things. */
export type DirectLayout = 'list' | 'tabs'
const LAYOUT = 'direct.layout'

export const readLayout = (): DirectLayout => (localStorage.getItem(LAYOUT) === 'tabs' ? 'tabs' : 'list')
export const saveLayout = (layout: DirectLayout) => localStorage.setItem(LAYOUT, layout)

/** Numbers terminals that share a machine and folder, oldest first; the first and any alone go without. */
export function terminalNumbers(terminals: { id: string; machineId?: string; cwd?: string }[]): Map<string, number> {
  const seen = new Map<string, number>()
  const numbers = new Map<string, number>()
  // Ids start with their creation time.
  for (const { id, machineId, cwd } of [...terminals].sort((a, b) => (a.id < b.id ? -1 : 1))) {
    const place = JSON.stringify([machineId, cwd ?? ''])
    const number = (seen.get(place) ?? 0) + 1
    seen.set(place, number)
    if (number > 1) numbers.set(id, number)
  }
  return numbers
}
