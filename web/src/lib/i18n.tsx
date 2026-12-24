import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { LANGUAGES, type Lang } from '../locales'
import { PRODUCT_NAME } from './brand'

export { LANGUAGES, type Lang }

export type TFunction = (key: string, vars?: Record<string, string | number>) => string

/** The messages downloaded so far. */
const loaded: Partial<Record<Lang, Record<string, string | undefined>>> = {}

async function load(lang: Lang) {
  loaded[lang] ??= (await LANGUAGES[lang].load()).default
}

interface I18nValue {
  lang: Lang
  setLang: (lang: Lang) => void
  t: TFunction
}

/**
 * A message that counts something may have a form per plural category,
 * keyed `key#one`, `key#few` and so on; the plain key is the `other` form.
 * Languages without plurals, such as Japanese, need only the plain key.
 */
function pick(lang: Lang, key: string, vars?: Record<string, string | number>) {
  const messages = loaded[lang]
  const count = vars?.count
  if (messages && typeof count === 'number') {
    const form = messages[`${key}#${new Intl.PluralRules(LANGUAGES[lang].locale).select(count)}`]
    if (form) return form
  }
  return messages?.[key] ?? key
}

function format(lang: Lang, key: string, vars?: Record<string, string | number>) {
  let value = pick(lang, key, vars).replaceAll('{brand}', PRODUCT_NAME)
  if (vars) {
    for (const [name, replacement] of Object.entries(vars)) {
      value = value.replaceAll(`{${name}}`, () => String(replacement)) // a name may hold "$&"
    }
  }
  return value
}

function storedLang(): Lang {
  try {
    const saved = localStorage.getItem('tandemesh.lang')
    if (saved && Object.hasOwn(LANGUAGES, saved)) return saved as Lang
  } catch {
    // storage unavailable: fall back to the browser language
  }
  for (const tag of navigator.languages ?? [navigator.language]) {
    const match = matchLanguage(tag)
    if (match) return match
  }
  return 'en'
}

/**
 * The language to show for a BCP 47 tag. Chinese splits by script: Taiwan,
 * Hong Kong and Macau write Traditional Chinese, which has one locale here.
 */
export function matchLanguage(tag: string): Lang | undefined {
  const lower = tag.toLowerCase()
  const candidates = lower.startsWith('zh')
    ? /-(hant|tw|hk|mo)\b/.test(lower)
      ? ['zh-Hant', 'zh']
      : ['zh']
    : [lower.split('-')[0]]
  return candidates.find((code): code is Lang => Object.hasOwn(LANGUAGES, code))
}

/** The language shown now, for formatting outside React. */
let current: Lang = 'en'

function locale() {
  return LANGUAGES[current].locale
}

/** A date and time in the language shown, such as in a list's "updated" column. */
export function formatDateTime(value: string | number | Date, options?: Intl.DateTimeFormatOptions) {
  return new Date(value).toLocaleString(locale(), options)
}

export function formatDate(value: string | number | Date, options?: Intl.DateTimeFormatOptions) {
  return new Date(value).toLocaleDateString(locale(), options)
}

export function formatTime(value: string | number | Date, options?: Intl.DateTimeFormatOptions) {
  return new Date(value).toLocaleTimeString(locale(), options)
}

/** "3 min. ago" in the language shown; a date once it is over a month old. */
export function formatAgo(value: string | number | Date) {
  const minutes = Math.max(0, Math.floor((Date.now() - new Date(value).getTime()) / 60_000))
  const ago = new Intl.RelativeTimeFormat(locale(), { numeric: 'auto', style: 'short' })
  if (minutes < 1) return ago.format(0, 'second')
  if (minutes < 60) return ago.format(-minutes, 'minute')
  if (minutes < 24 * 60) return ago.format(-Math.floor(minutes / 60), 'hour')
  const days = Math.floor(minutes / (24 * 60))
  return days <= 30 ? ago.format(-days, 'day') : formatDate(value)
}

/** Downloads the saved language; the app needs it before it renders. */
export const loadSavedLanguage = () => load(storedLang())

/** Translates outside React (e.g. in the API client) using the saved language. */
export function translate(key: string, vars?: Record<string, string | number>) {
  return format(storedLang(), key, vars)
}

const I18nContext = createContext<I18nValue>({ lang: 'en', setLang: () => {}, t: (key) => key })

export function I18nProvider({ children }: { children: ReactNode }) {
  const [lang, show] = useState<Lang>(storedLang)
  current = lang

  // The old language stays until the new one is here, or for good if it
  // cannot be downloaded.
  const setLang = (next: Lang) => {
    load(next).then(() => show(next), () => {})
  }

  useEffect(() => {
    localStorage.setItem('tandemesh.lang', lang)
    document.documentElement.lang = lang
    if ('wails' in window) {
      // Loaded here, not imported: the desktop client reads messages from this
      // module. An older shell has no such route; its tray keeps its language.
      import('./desktop').then(({ desktopApi }) => desktopApi.setLanguage(lang)).catch(() => {})
    }
  }, [lang])

  const t = (key: string, vars?: Record<string, string | number>) => format(lang, key, vars)

  return <I18nContext.Provider value={{ lang, setLang, t }}>{children}</I18nContext.Provider>
}

export function useI18n() {
  return useContext(I18nContext)
}
