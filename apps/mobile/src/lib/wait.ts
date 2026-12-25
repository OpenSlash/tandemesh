import type { RunWait } from './api'
import type { useI18n } from './i18n'

/** What keeps a message from starting, in words. */
export function waitText(t: ReturnType<typeof useI18n>['t'], wait: RunWait): string {
  const params = { machine: wait.machine ?? '', runtime: wait.runtime ?? '' }
  if (wait.reason === 'offline') return t('wait.offline', params)
  if (wait.reason === 'busy') return t(wait.machine ? 'wait.busy' : 'wait.busyAny', params)
  return t(wait.machine ? 'wait.runtime' : 'wait.runtimeAny', params)
}
