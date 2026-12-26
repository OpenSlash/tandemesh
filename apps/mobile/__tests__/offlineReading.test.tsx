import { useState } from 'react'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { ConnectionGate, useConnection } from '../src/components/ConnectionGate'
import { Button } from '../src/components/ui/button'
import { TandemeshApiError, WORKSPACES_PATH } from '../src/lib/api'
import { cacheGeneration, clearCache, recall, remember } from '../src/lib/cache'
import { connect } from '../src/lib/connection'
import { useConnectivity } from '../src/lib/SessionContext'

jest.mock('../src/lib/connection', () => ({
  connect: jest.fn(),
  isUnauthorized: (error: { status?: number }) => error.status === 401,
}))
jest.mock('lucide-react-native', () => ({ ChevronRight: 'ChevronRight' }))
jest.mock('../src/components/ui/icon', () => ({ Icon: 'Icon' }))
jest.mock('@react-native-async-storage/async-storage', () => ({
  default: { getAllKeys: async () => [], multiGet: async () => [], setItem: async () => undefined, multiRemove: async () => undefined },
}))
jest.mock('../src/lib/tailnet', () => ({ wakeTailnet: async () => undefined }))
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: (key: string) => key }), formatTime: () => '10:32', formatDate: () => 'Dec 25' }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
jest.mock('../src/components/Screen', () => ({ Screen: 'Screen', BelowTop: 'BelowTop', useTopInset: () => 0 }))
jest.mock('../src/components/ui/dialog', () => ({}))
jest.mock('../src/components/BrandLoader', () => ({ BrandLoader: 'BrandLoader' }))
jest.mock('../src/components/HostList', () => ({ HostList: 'HostList' }))

const host = 'https://lan.invalid'
const answer = { host, workspaces: [{ id: 'w', name: 'Main' }] }
const unreachable = new TandemeshApiError('no answer', 0, 'E_NETWORK')
const mounted = jest.fn()
let report: (reachable: boolean) => void
let seen: { offline: boolean; reconnects: number }

function Page() {
  useState(() => mounted())
  report = useConnection().report
  seen = useConnectivity()
  return <Button online testID="approve" />
}

function strip(view: ReactTestRenderer) {
  return JSON.stringify(view.toJSON()).includes('connect.updatedAt')
}

function approve(view: ReactTestRenderer) {
  return view.root.findAllByProps({ testID: 'approve' }).some((node) => node.props.disabled === true)
}

let view: ReactTestRenderer

beforeEach(async () => {
  jest.useFakeTimers()
  mounted.mockClear()
  jest.mocked(connect).mockReset().mockResolvedValue(answer)
  await launch()
})

const launch = () =>
  act(async () => {
    view = create(<ConnectionGate session={{ host, token: 't', hosts: [host] }} onSessionChange={jest.fn()} onSignOut={jest.fn()}><Page /></ConnectionGate>)
  })

afterEach(() => {
  act(() => view.unmount())
  jest.useRealTimers()
})

test('one failed request does not disturb a connection that works', async () => {
  await act(async () => report(false))
  expect(strip(view)).toBe(false)
  expect(approve(view)).toBe(false)
})

test('pages stay while the plane is away, with their actions resting', async () => {
  jest.mocked(connect).mockRejectedValue(unreachable)
  await act(async () => report(false))
  for (let i = 0; i < 20; i++) await act(async () => { await jest.advanceTimersByTimeAsync(5000) })
  expect(strip(view)).toBe(true)
  expect(approve(view)).toBe(true)
  expect(mounted).toHaveBeenCalledTimes(1)

  const before = seen.reconnects
  jest.mocked(connect).mockResolvedValue(answer)
  await act(async () => { await jest.advanceTimersByTimeAsync(5000) })
  expect(strip(view)).toBe(false)
  expect(approve(view)).toBe(false)
  expect(seen.reconnects).toBe(before + 1)
  expect(mounted).toHaveBeenCalledTimes(1)
})

test('a pairing refused twice ends the pages and empties what was kept', async () => {
  remember(WORKSPACES_PATH, JSON.stringify({ items: answer.workspaces }), cacheGeneration())
  jest.mocked(connect).mockRejectedValue(new TandemeshApiError('removed', 401))
  await act(async () => report(false))
  await act(async () => { await jest.advanceTimersByTimeAsync(5000) })
  expect(JSON.stringify(view.toJSON())).toContain('connect.unauthorizedTitle')
  expect(recall(WORKSPACES_PATH)).toBeUndefined()
})

test('pages open from what was kept when the plane is away at launch', async () => {
  act(() => view.unmount())
  mounted.mockClear()
  remember(WORKSPACES_PATH, JSON.stringify({ items: answer.workspaces }), cacheGeneration())
  jest.mocked(connect).mockRejectedValue(unreachable)
  await launch()
  expect(mounted).toHaveBeenCalledTimes(1)
  expect(strip(view)).toBe(true)
  await clearCache()
})
