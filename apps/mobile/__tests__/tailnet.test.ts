const mockForward = jest.fn(async (_target: string) => 52036)
const mockResume = jest.fn(async () => undefined)
let mockState = 'running'

jest.mock('react-native', () => ({
  Platform: { OS: 'ios', constants: { interfaceIdiom: 'phone' } },
  NativeModules: {
    TandemeshTailnet: {
      start: jest.fn(async () => undefined),
      stop: jest.fn(async () => undefined),
      status: jest.fn(async () => JSON.stringify({ state: mockState })),
      forward: (target: string) => mockForward(target),
      resume: () => mockResume(),
    },
  },
}))

import { connect } from '../src/lib/connection'
import { isTailnetUrl, nodeHostname, routed, startTailnet, stopTailnet, wakeTailnet } from '../src/lib/tailnet'

// Nothing is written to the phone here.
jest.mock('../src/lib/cache', () => ({ cacheGeneration: () => 0, isKept: () => false }))

test('names each node after its device as a DNS label', () => {
  expect(nodeHostname('SM-A5070', 'k3f9')).toBe('tandemesh-sm-a5070-k3f9')
  expect(nodeHostname('iphone', '0a1b')).toBe('tandemesh-iphone-0a1b')
  expect(nodeHostname('Pixel 8 Pro_', 'zz9')).toBe('tandemesh-pixel-8-pro-zz9')
  expect(nodeHostname('x'.repeat(80), 'abcd').length).toBeLessThanOrEqual(63)
})

test('recognizes plain-HTTP tailnet addresses only', () => {
  expect(isTailnetUrl('http://100.64.0.1')).toBe(true)
  expect(isTailnetUrl('http://100.127.255.1:8080')).toBe(true)
  expect(isTailnetUrl('http://plane.tail1.ts.net')).toBe(true)
  expect(isTailnetUrl('https://plane.tail1.ts.net')).toBe(false)
  expect(isTailnetUrl('http://100.128.0.1')).toBe(false)
  expect(isTailnetUrl('http://192.168.1.10:8080')).toBe(false)
})

test('connects to a tailnet plane through the node and keeps its real address', async () => {
  globalThis.fetch = jest.fn(async (input: RequestInfo | URL) => {
    const url = String(input)
    if (!url.startsWith('http://127.0.0.1:52036/')) throw new TypeError('Network request failed')
    return { ok: true, status: 200, json: async () => ({ items: [{ id: 'w1', name: 'Main' }] }), text: async () => '{}' } as Response
  }) as typeof fetch

  const result = await connect(['http://100.64.0.1'], 't')

  expect(result.host).toBe('http://100.64.0.1')
  expect(mockForward).toHaveBeenCalledWith('100.64.0.1:80')
  expect(routed('ws://100.64.0.1/api/v1/live/hosts/h/ws?client=mobile')).toBe('ws://127.0.0.1:52036/api/v1/live/hosts/h/ws?client=mobile')
  expect(routed('http://100.64.0.2/x')).toBe('http://100.64.0.2/x')
})

test('leaves addresses alone while the node is not running', async () => {
  mockState = 'needs_login'
  mockForward.mockClear()
  globalThis.fetch = jest.fn(async () => {
    throw new TypeError('Network request failed')
  }) as typeof fetch
  await expect(connect(['http://100.64.0.9'], 't')).rejects.toBeTruthy()
  expect(mockForward).not.toHaveBeenCalled()
})

test('coming back to the app leaves native code alone unless the node is on', async () => {
  await wakeTailnet()
  expect(mockResume).not.toHaveBeenCalled()
  await startTailnet('')
  await wakeTailnet()
  expect(mockResume).toHaveBeenCalledTimes(1)
  await stopTailnet()
  await wakeTailnet()
  expect(mockResume).toHaveBeenCalledTimes(1)
})
