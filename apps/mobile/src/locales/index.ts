import en, { type Messages } from './en'
import zh from './zh'
import zhHant from './zh-Hant'
import ja from './ja'
import ko from './ko'
import fr from './fr'
import de from './de'

/**
 * The languages to choose from. To add one, write its messages in a file
 * here and list it: the type check names any message it lacks.
 */
export const LANGUAGES = {
  en: { name: 'English', locale: 'en-US', messages: en },
  zh: { name: '简体中文', locale: 'zh-CN', messages: zh },
  'zh-Hant': { name: '繁體中文', locale: 'zh-TW', messages: zhHant },
  ja: { name: '日本語', locale: 'ja-JP', messages: ja },
  ko: { name: '한국어', locale: 'ko-KR', messages: ko },
  fr: { name: 'Français', locale: 'fr-FR', messages: fr },
  de: { name: 'Deutsch', locale: 'de-DE', messages: de },
} satisfies Record<string, { name: string; locale: string; messages: Messages }>

export type Lang = keyof typeof LANGUAGES
