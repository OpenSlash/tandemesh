import { connect } from '../src/lib/connection'
import { TandemeshApiError } from '../src/lib/api'

// Nothing is written to the phone here.
jest.mock('../src/lib/cache', () => ({ cacheGeneration: () => 0, isKept: () => false }))

type Reply = { status: number; body?: unknown } | 'network' | 'hang'

function mockFetch(replies: Record<string, Reply>) {
  globalThis.fetch = jest.fn((input: RequestInfo | URL) => {
    const url = String(input)
    const host = Object.keys(replies).find((key) => url.startsWith(key))
    const reply = host ? replies[host] : 'network'
    if (reply === 'network') return Promise.reject(new TypeError('Network request failed'))
    if (reply === 'hang') return new Promise<Response>(() => undefined)
    return Promise.resolve({
      ok: reply.status < 300,
      status: reply.status,
      json: async () => reply.body,
      text: async () => JSON.stringify(reply.body ?? {}),
    } as Response)
  }) as typeof fetch
}

const workspaces = { status: 200, body: { items: [{ id: 'w1', name: 'Main' }] } }

afterEach(() => {
  jest.useRealTimers()
})

test('settles on the address that answers', async () => {
  mockFetch({ 'http://10.0.0.2:8080': 'network', 'http://100.64.0.2:8080': workspaces })
  const result = await connect(['http://10.0.0.2:8080', 'http://100.64.0.2:8080/'], 't')
  expect(result.host).toBe('http://100.64.0.2:8080')
  expect(result.workspaces).toHaveLength(1)
})

test('times out an address that never answers', async () => {
  jest.useFakeTimers()
  mockFetch({ 'http://10.0.0.2:8080': 'hang' })
  const pending = connect(['http://10.0.0.2:8080'], 't')
  jest.advanceTimersByTime(7000)
  await expect(pending).rejects.toMatchObject({ code: 'E_NETWORK' })
})

test('reports a revoked token over network failures', async () => {
  mockFetch({
    'http://10.0.0.2:8080': 'network',
    'http://100.64.0.2:8080': { status: 401, body: { error: { code: 'E_AUTH', message: 'unauthorized' } } },
  })
  const failure = await connect(['http://10.0.0.2:8080', 'http://100.64.0.2:8080'], 't').catch((error) => error)
  expect(failure).toBeInstanceOf(TandemeshApiError)
  expect(failure.status).toBe(401)
})

test('rejects when there is no address', async () => {
  await expect(connect([], 't')).rejects.toMatchObject({ code: 'E_NETWORK' })
})
