export type ACPSetting = {
  kind: 'mode' | 'select' | 'boolean'
  id: string
  current: string
  name?: string
  description?: string
  /** ACP's category, such as mode or thought_level, which names the setting in the reader's language. */
  category?: string
  options: { id: string; title?: string; detail?: string }[]
}

const text = (s: unknown) => typeof s === 'string' && s ? s : undefined

// A catalog replaces all choices. Heartbeats without one must not clear it.
export function readACPSettings(raw: unknown): ACPSetting[] | undefined {
  if (!Array.isArray(raw)) return undefined
  const settings: ACPSetting[] = []
  for (const item of raw) {
    if (!item || !['mode', 'select', 'boolean'].includes(item.kind) || !text(item.id) || !text(item.current) || !Array.isArray(item.options)) continue
    const options: ACPSetting['options'] = []
    for (const option of item.options) {
      if (text(option?.id)) options.push({ id: option.id, title: text(option.title), detail: text(option.detail) })
    }
    if (options.length) settings.push({ kind: item.kind, id: item.id, current: item.current, name: text(item.name), description: text(item.description), category: text(item.category), options })
  }
  return settings
}

// The categories ACP defines; an agent's own (prefixed "_") keep the agent's name.
const settingCategory = (setting: ACPSetting) => setting.category ?? (setting.kind === 'mode' ? 'mode' : '')
export const isMode = (setting: ACPSetting) => settingCategory(setting) === 'mode'

const CATEGORY_KEYS = new Map([['mode', 'live.acpMode'], ['thought_level', 'live.acpThought']])

/** What a setting is called: the reader's word for a known category, else the agent's name. */
export function acpName(setting: ACPSetting, t: (key: string) => string) {
  const key = CATEGORY_KEYS.get(settingCategory(setting))
  return key ? t(key) : setting.name || setting.id
}

export function acpLabel(setting: ACPSetting, value: string, on: string, off: string) {
  if (setting.kind === 'boolean') return value === 'true' ? on : off
  return setting.options.find(option => option.id === value)?.title || value
}

export function acpSelection(setting: ACPSetting, value: string) {
  return { acp_setting: { kind: setting.kind, id: setting.id, value } }
}
