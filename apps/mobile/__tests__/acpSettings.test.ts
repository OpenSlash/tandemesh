import { acpLabel, acpName, acpSelection, readACPSettings, type ACPSetting } from '../src/lib/acpSettings'

const mode = { id: 'style', kind: 'select', current: 'ask', name: 'Mode', options: [{ id: 'ask', title: 'Ask' }, { id: 'plan', title: 'Plan' }] }

test('only a settings catalog replaces previous choices', () => {
  expect(readACPSettings(undefined)).toBeUndefined()
  expect(readACPSettings([])).toEqual([])
  expect(readACPSettings([null, { ...mode, kind: 'unknown' }, { ...mode, options: [null, {}] }, mode])).toEqual([mode])
})

test('changes send only IDs, never optimistic state or labels', () => {
  const [item] = readACPSettings([mode])!
  expect(acpSelection(item, 'plan')).toEqual({ acp_setting: { kind: 'select', id: 'style', value: 'plan' } })
  expect(acpLabel(item, item.current, 'On', 'Off')).toBe('Ask')
  expect(acpLabel(item, 'other', 'On', 'Off')).toBe('other')
})

test('boolean labels are localized independently of the choice IDs', () => {
  const [item] = readACPSettings([{ kind: 'boolean', id: 'intro', current: 'false', options: [{ id: 'true' }, { id: 'false' }] }])!
  expect(acpLabel(item, item.current, 'Yes', 'No')).toBe('No')
  expect(acpLabel(item, 'true', 'Yes', 'No')).toBe('Yes')
  expect(acpSelection(item, 'true').acp_setting.value).toBe('true')
})

describe('acpName', () => {
  const t = (key: string) => `[${key}]`
  const setting = (fields: Partial<ACPSetting>): ACPSetting => ({ kind: 'select', id: 'x', current: 'a', options: [{ id: 'a' }], ...fields })

  it('names ACP categories in the reader language', () => {
    expect(acpName(setting({ category: 'thought_level', name: 'Reasoning effort' }), t)).toBe('[live.acpThought]')
    expect(acpName(setting({ kind: 'mode', name: 'Mode' }), t)).toBe('[live.acpMode]')
  })

  it('keeps the agent name for its own settings', () => {
    expect(acpName(setting({ category: '_fast', name: 'Fast mode' }), t)).toBe('Fast mode')
    expect(acpName(setting({ id: 'collab' }), t)).toBe('collab')
    expect(acpName(setting({ category: '__proto__', name: 'Odd' }), t)).toBe('Odd')
  })
})
