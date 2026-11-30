import { TandemeshApiError } from './api'
import type { TranslationKey } from './i18n'

type Translate = (key: TranslationKey, params?: Record<string, string | number>) => string

export function userFacingError(error: unknown, t: Translate): string {
  if (error instanceof TandemeshApiError && error.code === 'E_NETWORK') {
    return t('common.networkError')
  }
  if (error instanceof Error && error.message.trim()) return error.message
  return String(error)
}

export function isNetworkError(error: unknown): boolean {
  return error instanceof TandemeshApiError && error.code === 'E_NETWORK'
}
