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
