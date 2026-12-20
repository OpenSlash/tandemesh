import { translate } from './i18n'

/**
 * ApiError is what every failed API call throws. `message` is always readable
 * text for the user: never a raw JSON body, HTML page or stack trace. The
 * original response stays on `detail` for debugging.
 */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly detail: string
  /** HTTP status the third-party platform returned, when the failure came from one. */
  readonly upstreamStatus: number

  constructor(message: string, status: number, code = '', detail = '', upstreamStatus = 0) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.detail = detail
    this.upstreamStatus = upstreamStatus
  }
}

const providerNames: Record<string, string> = {
  github: 'GitHub',
  gitlab: 'GitLab',
  gitea: 'Gitea / Forgejo',
  gitee: 'Gitee',
  jira: 'Jira',
  linear: 'Linear',
  plane: 'Plane',
  notion: 'Notion',
  outline: 'Outline',
  outlook: 'Outlook',
  slack: 'Slack',
  feishu: 'Feishu',
  feishudocs: 'Feishu Docs',
  discord: 'Discord',
  telegram: 'Telegram',
  teams: 'Microsoft Teams',
  dingtalk: 'DingTalk',
  wecom: 'WeCom',
}

/** A provider's official name; plugins, which are not listed here, get their id capitalized. */
export function providerName(id: string) {
  const key = id.toLowerCase()
  return providerNames[key] ?? key.charAt(0).toUpperCase() + key.slice(1)
}

// Adapters report upstream failures as "<provider>[ <op>]: status <code>: <body>".
const upstreamPattern = /^([a-z][a-z0-9_-]*)\b[^:]*:\s*status (\d{3})\b/i

function upstreamMessage(message: string): string | null {
  const match = upstreamPattern.exec(message)
  if (!match) return null
  const provider = providerName(match[1])
  const status = Number(match[2])
  if (status === 401) return translate('error.upstreamAuth', { provider })
  if (status === 403) return translate('error.upstreamForbidden', { provider })
  if (status === 404) return translate('error.upstreamNotFound', { provider })
  if (status === 429) return translate('error.upstreamRateLimit', { provider })
  if (status >= 500) return translate('error.upstreamDown', { provider })
  return translate('error.upstreamFailed', { provider, status })
}

function statusMessage(status: number) {
  if (status === 401) return translate('error.unauthorized')
  if (status === 403) return translate('error.forbidden')
  if (status === 404) return translate('error.notFound')
  if (status === 409) return translate('error.conflict')
  if (status >= 500) return translate('error.server')
  return translate('error.unknown', { status })
}

/** Text that is safe to show as-is: short, single-purpose, no markup or JSON. */
function readable(text: string) {
  const value = text.trim()
  return value !== '' && value.length <= 300 && !/[{}<>]/.test(value)
}

function parseEnvelope(body: string): { code: string; message: string } | null {
  try {
    const parsed: unknown = JSON.parse(body)
    if (parsed && typeof parsed === 'object' && 'error' in parsed) {
      const error = (parsed as { error: unknown }).error
      if (error && typeof error === 'object') {
        const { code, message } = error as { code?: unknown; message?: unknown }
        return { code: typeof code === 'string' ? code : '', message: typeof message === 'string' ? message : '' }
      }
      if (typeof error === 'string') return { code: '', message: error }
    }
  } catch {
    // not JSON: handled by the caller
  }
  return null
}

/** Builds the ApiError for a non-2xx response body. */
export function apiErrorFrom(status: number, body: string): ApiError {
  const envelope = parseEnvelope(body)
  const raw = envelope?.message ?? ''
  const upstream = upstreamPattern.exec(raw)
  // Only the API's own error envelope carries messages meant for people;
  // plain-text or HTML bodies come from proxies and http.Error.
  const message = upstreamMessage(raw) ?? (readable(raw) ? raw.trim() : statusMessage(status))
  return new ApiError(message, status, envelope?.code ?? '', body, upstream ? Number(upstream[2]) : 0)
}

/** The ApiError for a request that never got a response. */
export function networkError(cause: unknown): ApiError {
  return new ApiError(translate('error.network'), 0, 'E_NETWORK', String(cause))
}

/** Readable text for any thrown value, for places that catch unknown errors. */
export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) return error.message
  if (error instanceof Error && readable(error.message)) return error.message
  return translate('error.generic')
}
