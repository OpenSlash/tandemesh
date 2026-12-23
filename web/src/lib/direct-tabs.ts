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
