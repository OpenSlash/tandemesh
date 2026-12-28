import { exchangePairing } from '../src/lib/api'

const answerAfter = (ms: number) =>
  jest.spyOn(globalThis, 'fetch').mockImplementation(
    () => new Promise((resolve) => setTimeout(() => resolve({ ok: true, status: 200, json: async () => ({ token: 't' }) } as Response), ms)),
  )

beforeEach(() => jest.useFakeTimers())
afterEach(() => {
  jest.useRealTimers()
  jest.restoreAllMocks()
})

test('the only address gets time to answer, such as a plane that was asleep', async () => {
  answerAfter(12_000)
  const pairing = exchangePairing('https://plane.invalid', 'ABCD-EFGH', 'Phone', 'ios')
  await jest.advanceTimersByTimeAsync(12_000)
  await expect(pairing).resolves.toEqual({ token: 't' })
})

test('an address with others after it is given up soon', async () => {
  answerAfter(12_000)
  const pairing = expect(exchangePairing('https://plane.invalid', 'ABCD-EFGH', 'Phone', 'ios', true)).rejects.toThrow()
  await jest.advanceTimersByTimeAsync(6_000)
  await pairing
})
