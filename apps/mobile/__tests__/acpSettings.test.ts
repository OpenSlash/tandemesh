import { acpLabel, acpSelection, readACPSettings } from '../src/lib/acpSettings'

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
