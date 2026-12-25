import React from 'react'
import { DeviceEventEmitter } from 'react-native'
import renderer, { act } from 'react-test-renderer'

jest.mock('react-native', () => ({
  Platform: { OS: 'harmony' },
  StatusBar: { currentHeight: 38 },
  StyleSheet: { create: (styles: unknown) => styles },
  View: 'View',
  TurboModuleRegistry: { get: () => ({ getInitialInsets: () => ({ bottom: 28 }) }) },
  DeviceEventEmitter: { addListener: jest.fn(() => ({ remove: jest.fn() })) },
}))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
// NativeWind's needs the real React Native.
jest.mock('nativewind/jsx-runtime', () => jest.requireActual('react/jsx-runtime'))

import { useBottomInset } from '../src/components/Screen'

test('HarmonyOS keeps clear of the gesture bar and follows its size', async () => {
  let bottom = -1
  function Probe() {
    bottom = useBottomInset()
    return null
  }
  let tree!: renderer.ReactTestRenderer
  await act(async () => { tree = renderer.create(<Probe />) })
  expect(bottom).toBe(28)
  await act(async () => {
    for (const [, listener] of jest.mocked(DeviceEventEmitter.addListener).mock.calls) listener({ bottom: 0 })
  })
  expect(bottom).toBe(0)
  await act(async () => tree.unmount())
})
