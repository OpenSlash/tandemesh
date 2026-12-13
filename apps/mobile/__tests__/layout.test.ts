jest.mock('react-native', () => ({ useWindowDimensions: () => ({ width: 0, height: 0 }) }))

import { layoutFor } from '../src/lib/layout'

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
