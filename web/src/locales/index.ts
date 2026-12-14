import type { Messages } from './en'

/**
 * The languages to choose from. To add one, write its messages in a file
 * here and list it: the type check names any message it lacks. Each is
 * downloaded only when it is used.
 */
export const LANGUAGES = {
  en: { name: 'English', locale: 'en-US', load: () => import('./en') },
  zh: { name: '简体中文', locale: 'zh-CN', load: () => import('./zh') },
  'zh-Hant': { name: '繁體中文', locale: 'zh-TW', load: () => import('./zh-Hant') },
  ja: { name: '日本語', locale: 'ja-JP', load: () => import('./ja') },
  ko: { name: '한국어', locale: 'ko-KR', load: () => import('./ko') },
  fr: { name: 'Français', locale: 'fr-FR', load: () => import('./fr') },
  de: { name: 'Deutsch', locale: 'de-DE', load: () => import('./de') },
} satisfies Record<string, { name: string; locale: string; load: () => Promise<{ default: Messages }> }>

export type Lang = keyof typeof LANGUAGES
