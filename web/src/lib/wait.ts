import type { RunWait } from './api'

/** What keeps a message from starting, in words. */
export function waitText(t: (key: string, vars?: Record<string, string | number>) => string, wait: RunWait): string {
  const key = wait.reason === 'offline' || wait.machine ? `wait.${wait.reason}` : `wait.${wait.reason}Any`
  return t(key, { machine: wait.machine ?? '', runtime: wait.runtime ?? '' })
}
