import en, { type Messages } from './en'
import zh from './zh'

/**
 * The languages to choose from. To add one, write its messages in a file
 * here and list it: the type check names any message it lacks.
 */
export const LANGUAGES = {
  en: { name: 'English', locale: 'en-US', messages: en },
  zh: { name: '简体中文', locale: 'zh-CN', messages: zh },
} satisfies Record<string, { name: string; locale: string; messages: Messages }>

export type Lang = keyof typeof LANGUAGES
