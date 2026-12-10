import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { LANGUAGES, type Lang } from '../locales'
import { PRODUCT_NAME } from './brand'

export { LANGUAGES, type Lang }

export type TFunction = (key: string, vars?: Record<string, string | number>) => string

/** The messages downloaded so far. */
const loaded: Partial<Record<Lang, Record<string, string>>> = {}

async function load(lang: Lang) {
  loaded[lang] ??= (await LANGUAGES[lang].load()).default
}

interface I18nValue {
  lang: Lang
  setLang: (lang: Lang) => void
  t: TFunction
}

function format(lang: Lang, key: string, vars?: Record<string, string | number>) {
  let value = (loaded[lang]?.[key] ?? key).replaceAll('{brand}', PRODUCT_NAME)
  if (vars) {
    for (const [name, replacement] of Object.entries(vars)) {
      value = value.replaceAll(`{${name}}`, String(replacement))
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
  const spoken = navigator.language.toLowerCase().split('-')[0]
  return Object.hasOwn(LANGUAGES, spoken) ? (spoken as Lang) : 'en'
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

  // The old language stays until the new one is here, or for good if it
  // cannot be downloaded.
  const setLang = (next: Lang) => {
    load(next).then(() => show(next), () => {})
  }

  useEffect(() => {
    localStorage.setItem('tandemesh.lang', lang)
    document.documentElement.lang = lang
  }, [lang])

  const t = (key: string, vars?: Record<string, string | number>) => format(lang, key, vars)

  return <I18nContext.Provider value={{ lang, setLang, t }}>{children}</I18nContext.Provider>
}

export function useI18n() {
  return useContext(I18nContext)
}
