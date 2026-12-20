import { TandemeshClient } from '../src/lib/api'

jest.mock('../src/lib/tailnet', () => ({ routed: (url: string) => url }))

afterEach(() => jest.restoreAllMocks())

test('isolation needs a dedicated route; never retry in the source on an older plane', async () => {
  const fetch = jest.spyOn(globalThis, 'fetch')
    .mockResolvedValueOnce(new Response('{}', { status: 404 }))
    .mockResolvedValueOnce(new Response('{}'))
  const client = new TandemeshClient('https://plane.invalid/', '')
  const body = { workspaceId: 'w', machineId: 'm', runtimeId: 'mock', cwd: '/src' }
  await expect(client.openConversation(body, true)).rejects.toThrow()
  expect(fetch).toHaveBeenCalledTimes(1)
  expect(fetch.mock.calls[0][0]).toBe('https://plane.invalid/api/v1/conversations/worktree')
  expect(fetch.mock.calls[0][1]?.body).toBe(JSON.stringify(body))
  await client.openConversation(body)
  expect(fetch.mock.calls[1][0]).toBe('https://plane.invalid/api/v1/conversations')
})
