import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { useSavedSession } from '../src/lib/useSavedSession'

const mockGet = jest.fn()
jest.mock('react-native-keychain', () => ({
  getGenericPassword: (...args: unknown[]) => mockGet(...args),
  resetGenericPassword: async () => true,
}))
jest.mock('../src/lib/tailnet', () => ({ resumeTailnet: async () => undefined }))

const saved = { password: JSON.stringify({ host: 'https://plane.invalid', token: 't', hosts: [] }) }
let view: ReactTestRenderer
let state: ReturnType<typeof useSavedSession>

function Probe() {
  state = useSavedSession()
  return null
}

async function launch() {
  await act(async () => { view = create(<Probe />) })
  await act(async () => { await jest.advanceTimersByTimeAsync(10_000) })
}

beforeEach(() => {
  jest.useFakeTimers()
  mockGet.mockReset()
})
afterEach(() => {
  act(() => view.unmount())
  jest.useRealTimers()
})

test('a storage failure that passes keeps the phone paired', async () => {
  mockGet.mockRejectedValueOnce(new Error('locked')).mockResolvedValue(saved)
  await launch()
  expect(state.session?.token).toBe('t')
})

test('a storage failure that stays is reported, not shown as unpaired', async () => {
  mockGet.mockRejectedValue(new Error('locked'))
  await launch()
  expect(state).toMatchObject({ session: undefined, unreadable: true })

  mockGet.mockResolvedValue(saved)
  await act(async () => state.retry())
  expect(state).toMatchObject({ session: { token: 't' }, unreadable: false })
})

test('a phone without a saved pairing is unpaired', async () => {
  mockGet.mockResolvedValue(false)
  await launch()
  expect(state).toMatchObject({ session: null, unreadable: false })
})
