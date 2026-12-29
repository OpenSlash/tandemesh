import { Linking } from 'react-native'
import type { Lang } from './i18n'

/** The policy in the language shown; the website has one page per language of the app. */
export function privacyURL(lang: Lang): string {
  return `https://tandemesh.com/${lang === 'en' ? '' : `${lang.toLowerCase()}/`}privacy/`
}

export function openPrivacyPolicy(lang: Lang): void {
  void Linking.openURL(privacyURL(lang)).catch(() => undefined) // no browser; the store page has the link too
}
