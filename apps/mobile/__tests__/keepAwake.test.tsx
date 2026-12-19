import { AppState, type AppStateStatus } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { KeepAwakeProvider, useAwakeRequest, useAwakeSettings, useTerminalAwake } from '../src/lib/KeepAwake'
import { setScreenAwake } from '../src/lib/device'
import { loadPreference, savePreference } from '../src/lib/preferences'

jest.mock('../src/lib/device', () => ({ setScreenAwake: jest.fn() }))
jest.mock('../src/lib/preferences', () => ({ loadPreference: jest.fn(), savePreference: jest.fn() }))

let controller = false
let working = false
let screen: ReactTestRenderer
let settings: ReturnType<typeof useAwakeSettings>
let terminal: ReturnType<typeof useTerminalAwake>
let change: (state: AppStateStatus) => void
const original = AppState.currentState
function Requests() {
  settings = useAwakeSettings()
  terminal = useTerminalAwake(controller)
  useAwakeRequest(working && settings.mode === 'working')
  return null
}
const tree = () => <KeepAwakeProvider><Requests /></KeepAwakeProvider>
const update = () => act(() => screen.update(tree()))
const flags = () => jest.mocked(setScreenAwake).mock.calls.map(([enabled]) => enabled)

beforeEach(() => {
  AppState.currentState = 'active'
  jest.spyOn(AppState, 'addEventListener').mockImplementation((_event, listener) => {
    change = listener as typeof change
    return { remove: jest.fn() }
  })
  controller = working = false
  jest.mocked(loadPreference).mockResolvedValue(null)
})
afterEach(() => {
  act(() => screen.unmount())
  AppState.currentState = original
  jest.restoreAllMocks()
  jest.clearAllMocks()
})

async function mount() {
  await act(async () => { screen = create(tree()) })
}

test('system default leaves the display alone and a shortcut lasts only for the current takeover', async () => {
  controller = true
  await mount()
  expect(flags()).toEqual([])
  act(() => terminal.toggle?.())
  controller = false
  update()
  controller = true
  update()
  expect(flags()).toEqual([true, false])
  expect(savePreference).not.toHaveBeenCalled()
})

test('terminal mode ignores a working agent and does not light a returning viewer', async () => {
  working = true
  await mount()
  act(() => settings.select('terminal'))
  expect(flags()).toEqual([])
  controller = true
  update()
  act(() => change('background'))
  controller = false
  update()
  act(() => change('active'))
  expect(flags()).toEqual([true, false])
  expect(savePreference).toHaveBeenCalledWith('display.keepAwake', 'terminal')
})

test('working mode keeps overlapping requests alive until the last work completes', async () => {
  jest.mocked(loadPreference).mockResolvedValue('working')
  working = true
  await mount()
  controller = true
  update()
  working = false
  update()
  expect(flags()).toEqual([true])
  controller = false
  update()
  expect(flags()).toEqual([true, false])
})

test('always means foreground only and releases on unmount', async () => {
  AppState.currentState = 'background'
  jest.mocked(loadPreference).mockResolvedValue('always')
  await mount()
  expect(flags()).toEqual([])
  act(() => change('active'))
  act(() => change('inactive'))
  act(() => change('active'))
  act(() => screen.unmount())
  expect(flags()).toEqual([true, false, true, false])
})

test('late preference hydration cannot override the user selection', async () => {
  let resolve!: (s: string) => void
  jest.mocked(loadPreference).mockReturnValue(new Promise(r => { resolve = r }))
  await mount()
  act(() => settings.select('terminal'))
  await act(async () => resolve('always'))
  expect(settings.mode).toBe('terminal')
  expect(flags()).toEqual([])
})
