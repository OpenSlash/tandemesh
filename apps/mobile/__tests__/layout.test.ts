jest.mock('react-native', () => ({ useWindowDimensions: () => ({ width: 0, height: 0 }) }))

import { layoutFor, terminalKeyInset } from '../src/lib/layout'

test.each([
  ['phone upright', 402, 874, { rail: false, compactRail: false }],
  ['phone on its side', 874, 402, { rail: true, compactRail: true }],
  ['foldable outer display on its side', 678, 466, { rail: true, compactRail: true }],
  ['foldable outer display upright', 466, 678, { rail: false, compactRail: false }],
  ['foldable inner display upright', 669, 951, { rail: true, compactRail: false }],
  ['foldable inner display on its side', 951, 669, { rail: true, compactRail: false }],
  ['tablet upright', 820, 1180, { rail: true, compactRail: false }],
])('%s', (_name, width, height, expected) => {
  expect(layoutFor(width, height)).toEqual(expected)
})

test('only fill the missing part of the legacy landscape navigation strip', () => {
  expect(terminalKeyInset(true, true, 0)).toBe(48)
  expect(terminalKeyInset(true, true, 16)).toBe(32)
  expect(terminalKeyInset(true, true, 54)).toBe(0)
  expect(terminalKeyInset(false, true, 0)).toBe(0)
  expect(terminalKeyInset(true, false, 0)).toBe(0)
})
