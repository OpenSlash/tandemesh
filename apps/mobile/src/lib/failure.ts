import type { useI18n } from './i18n'

type TFunction = ReturnType<typeof useI18n>['t']

/** What a run's error code means to a person; codes not listed only show as they are. */
const KINDS = {
  E_MODEL_AUTH: 'auth',
  E_MODEL_QUOTA: 'quota',
  E_MODEL_CONTEXT: 'context',
  E_MODEL_NOT_FOUND: 'model',
  E_AGENT_MODEL: 'model',
  E_MODEL_RATE_LIMIT: 'rateLimit',
  E_MODEL_UNAVAILABLE: 'unavailable',
  E_AGENT_ERROR: 'agent',
  E_AGENT_RPC: 'agent',
  E_AGENT_START: 'start',
  E_AGENT_TIMEOUT: 'timeout',
  E_WORKSPACE: 'workspace',
  E_ISOLATION: 'isolation',
  E_ATTEMPTS: 'machine',
} as const

export interface Failure {
  title: string
  hint: string
  /** The message says more than title and hint do, so it need not be asked for. */
  telling: boolean
}

export function failureOf(t: TFunction, code?: string): Failure | undefined {
  if (!code || !(code in KINDS)) return undefined
  const kind = KINDS[code as keyof typeof KINDS]
  return { title: t(`failure.${kind}`), hint: t(`failure.${kind}Hint`), telling: !code.startsWith('E_MODEL_') && code !== 'E_AGENT_ERROR' }
}

/** A failure in a chat's transcript reads "CODE: message". */
export function splitFailure(text: string): { code?: string; message: string } {
  const match = /^(E_[A-Z_]+): ([\s\S]*)$/.exec(text)
  return match ? { code: match[1], message: match[2] } : { message: text }
}
