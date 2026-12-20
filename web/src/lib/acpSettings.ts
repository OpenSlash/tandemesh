export type ACPSetting = {
  kind: 'mode' | 'select' | 'boolean'
  id: string
  current: string
  name?: string
  description?: string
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
    if (options.length) settings.push({ kind: item.kind, id: item.id, current: item.current, name: text(item.name), description: text(item.description), options })
  }
  return settings
}

export function acpLabel(setting: ACPSetting, value: string, on: string, off: string) {
  if (setting.kind === 'boolean') return value === 'true' ? on : off
  return setting.options.find(option => option.id === value)?.title || value
}

export function acpSelection(setting: ACPSetting, value: string) {
  return { acp_setting: { kind: setting.kind, id: setting.id, value } }
}
