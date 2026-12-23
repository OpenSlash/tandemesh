import { createContext, useCallback, useContext, useEffect, useMemo, useState, type PropsWithChildren } from 'react'
import { I18nManager, NativeModules, Platform } from 'react-native'
import { LANGUAGES, type Lang } from '../locales'
import type { TranslationKey } from '../locales/en'
import { loadPreference, savePreference } from './preferences'

export { LANGUAGES, type Lang, type TranslationKey }

type PluralCategory = 'zero' | 'one' | 'two' | 'few' | 'many' | 'other'

/**
 * The plural category of a count. Not every JavaScript engine the app runs
 * on has Intl.PluralRules; without it, French counts 0 and 1 as one and the
 * rest count only 1.
 */
function plural(lang: Lang, count: number): PluralCategory {
  if (typeof Intl.PluralRules === 'function') {
    return new Intl.PluralRules(LANGUAGES[lang].locale).select(count)
  }
  if (LANGUAGES[lang].locale.startsWith('fr')) return count < 2 ? 'one' : 'other'
  return count === 1 ? 'one' : 'other'
}

/**
 * A message that counts something may have a form per plural category,
 * keyed `key#one`, `key#few` and so on; the plain key is the `other` form.
 */
export function translate(lang: Lang, key: TranslationKey, params?: Record<string, string | number>) {
  const messages: Record<string, string | undefined> = LANGUAGES[lang].messages
  const count = params?.count
  let text =
    (typeof count === 'number' ? messages[`${key}#${plural(lang, count)}`] : undefined) ??
    messages[key] ??
    LANGUAGES.en.messages[key] ??
    key
  if (params) {
    for (const [name, value] of Object.entries(params)) {
      text = text.split(`{${name}}`).join(String(value))
    }
  }
  return text
}

/**
 * The language to show for a BCP 47 tag or an Apple locale such as
 * zh_Hant_TW. Chinese splits by script: Taiwan, Hong Kong and Macau write
 * Traditional Chinese, which has one locale here.
 */
export function matchLanguage(tag: string): Lang | undefined {
  const lower = tag.toLowerCase().replaceAll('_', '-')
  const candidates = lower.startsWith('zh')
    ? /-(hant|tw|hk|mo)\b/.test(lower)
      ? ['zh-Hant', 'zh']
      : ['zh']
    : [lower.split('-')[0]]
  return candidates.find((code): code is Lang => Object.hasOwn(LANGUAGES, code))
}

export function detectLang(): Lang {
  try {
    const locale =
      // HarmonyOS reports it only here, and its Intl always says en-US.
      ((Platform.OS as string) === 'harmony' ? I18nManager.getConstants().localeIdentifier : undefined) ??
      NativeModules.I18nManager?.localeIdentifier ??
      NativeModules.SettingsManager?.settings?.AppleLocale ??
      Intl.DateTimeFormat().resolvedOptions().locale
    return matchLanguage(String(locale)) ?? 'en'
  } catch {
    return 'en'
  }
}

/** The language shown now, for formatting outside React. */
let current: Lang = 'en'

/** Dates and times in the language shown rather than the phone's. */
export function formatDate(value: string | number | Date, options?: Intl.DateTimeFormatOptions) {
  return new Date(value).toLocaleDateString(LANGUAGES[current].locale, options)
}

export function formatTime(value: string | number | Date, options?: Intl.DateTimeFormatOptions) {
  return new Date(value).toLocaleTimeString(LANGUAGES[current].locale, options)
}

interface I18nValue {
  lang: Lang
  setLang: (lang: Lang) => void
  t: (key: TranslationKey, params?: Record<string, string | number>) => string
}

const I18nContext = createContext<I18nValue | null>(null)

export function I18nProvider({ children }: PropsWithChildren) {
  const [lang, setLangState] = useState<Lang>(detectLang)
  current = lang

  useEffect(() => {
    void loadPreference('language').then((value) => {
      if (value && Object.hasOwn(LANGUAGES, value)) setLangState(value as Lang)
    })
  }, [])

  const setLang = useCallback((next: Lang) => {
    setLangState(next)
    void savePreference('language', next)
  }, [])
  const t = useCallback(
    (key: TranslationKey, params?: Record<string, string | number>) => translate(lang, key, params),
    [lang],
  )
  const value = useMemo(() => ({ lang, setLang, t }), [lang, setLang, t])
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}

export function useI18n(): I18nValue {
  const value = useContext(I18nContext)
  if (!value) throw new Error('I18nProvider is missing')
  return value
}
