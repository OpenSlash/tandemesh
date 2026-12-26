import { TandemeshClient } from '../src/lib/api'
import { MAX_ENTRY, MAX_TOTAL, cacheGeneration, clearCache, isKept, loadCache, recall, remember } from '../src/lib/cache'

const mockDisk = new Map<string, string>()
jest.mock('@react-native-async-storage/async-storage', () => ({
  default: {
    getAllKeys: async () => [...mockDisk.keys()],
    multiGet: async (keys: string[]) => keys.map((key) => [key, mockDisk.get(key) ?? null]),
    setItem: async (key: string, value: string) => { mockDisk.set(key, value) },
    multiRemove: async (keys: string[]) => { keys.forEach((key) => mockDisk.delete(key)) },
  },
}))

const kept = (path: string) => mockDisk.get(`tandemesh.cache.${path}`)

beforeEach(async () => {
  jest.useFakeTimers()
  await clearCache()
  mockDisk.clear()
})
afterEach(() => {
  jest.useRealTimers()
  jest.restoreAllMocks()
})

test.each([
  ['/api/v1/tasks?workspace=all&inbox=inbox', true],
  ['/api/v1/tasks/t1/activity?limit=500&view=milestones', true],
  ['/api/v1/runs/r1/transcript', true],
  ['/api/v1/sessions/s1/messages', true],
  ['/api/v1/runs/r1/diff', false],
  ['/api/v1/terminal-sessions', false],
  ['/api/v1/conversations/c1/transcript', false],
  ['/api/v1/directories?path=x', false],
])('%s is kept: %s', (path, expected) => {
  expect(isKept(path)).toBe(expected)
})

test('an answer is shown again after a restart', async () => {
  remember('/api/v1/tasks?a', '{"items":[1]}', cacheGeneration())
  await jest.advanceTimersByTimeAsync(3000)
  const saved = kept('/api/v1/tasks?a')
  expect(saved).toBeDefined()

  await clearCache()
  mockDisk.set('tandemesh.cache./api/v1/tasks?a', saved!)
  await loadCache()
  expect(recall('/api/v1/tasks?a')?.value).toEqual({ items: [1] })
})

test('emptying it also drops an answer still on its way', async () => {
  const asked = cacheGeneration()
  remember('/api/v1/me', '{}', asked)
  await clearCache()
  remember('/api/v1/me', '{}', asked)
  await jest.advanceTimersByTimeAsync(3000)
  expect(recall('/api/v1/me')).toBeUndefined()
  expect(mockDisk.size).toBe(0)
})

test('the oldest answers make room', async () => {
  const text = JSON.stringify('x'.repeat(MAX_ENTRY - 2))
  const count = Math.floor(MAX_TOTAL / MAX_ENTRY) + 1
  for (let i = 0; i < count; i++) {
    jest.setSystemTime(1000 * i)
    remember(`/api/v1/runs/${i}`, text, cacheGeneration())
  }
  await jest.advanceTimersByTimeAsync(3000)
  expect(recall('/api/v1/runs/0')).toBeUndefined()
  expect(kept('/api/v1/runs/0')).toBeUndefined()
  expect(recall(`/api/v1/runs/${count - 1}`)).toBeDefined()
})

test('an answer too large to keep does not leave the old one behind', () => {
  remember('/api/v1/runs/a', '1', cacheGeneration())
  remember('/api/v1/runs/a', 'x'.repeat(MAX_ENTRY + 1), cacheGeneration())
  expect(recall('/api/v1/runs/a')).toBeUndefined()
})

test('the saved client answers from what was kept and never asks the plane', async () => {
  const answer = { ok: true, status: 200, text: async () => '{"name":"sam","role":""}' } as Response
  const request = jest.spyOn(globalThis, 'fetch').mockResolvedValue(answer)
  const client = new TandemeshClient('https://plane.invalid', 't')
  await expect(client.saved.me()).rejects.toMatchObject({ code: 'E_NOT_KEPT' })
  expect(request).not.toHaveBeenCalled()
  await client.me()
  expect((await client.saved.me()).name).toBe('sam')
  await expect(client.saved.cancelRun('r1')).rejects.toMatchObject({ code: 'E_NOT_KEPT' })
  expect(request).toHaveBeenCalledTimes(1)
})
