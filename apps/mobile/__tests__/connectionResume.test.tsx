import { useState } from 'react'
import { AppState, type AppStateStatus } from 'react-native'
import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { ConnectionGate } from '../src/components/ConnectionGate'
import { connect } from '../src/lib/connection'
import { useScreenKey, useSession } from '../src/lib/SessionContext'

jest.mock('../src/lib/connection', () => ({ connect: jest.fn() }))
jest.mock('lucide-react-native', () => ({ ChevronRight: 'ChevronRight' }))
jest.mock('../src/components/ui/icon', () => ({ Icon: 'Icon' }))
jest.mock('../src/lib/tailnet', () => ({ wakeTailnet: async () => undefined }))
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: (key: string) => key }), formatTime: () => '10:32' }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
jest.mock('../src/components/Screen', () => ({ Screen: 'Screen', BelowTop: 'BelowTop', useTopInset: () => 0 }))
jest.mock('../src/components/ui/button', () => ({ Button: 'Button' }))
jest.mock('../src/components/ui/dialog', () => ({}))
jest.mock('../src/components/BrandLoader', () => ({ BrandLoader: 'BrandLoader' }))
jest.mock('../src/components/HostList', () => ({}))

const lan = 'https://lan.invalid'
const vpn = 'https://vpn.invalid'
const workspaces = [{ id: 'w', name: 'Main' }]
const mounted = jest.fn()

function Page({ name }: { name: string }) {
  const { host } = useSession()
  useState(() => mounted(name, host))
  return null
}

function Pages() {
  const direct = useScreenKey('Direct')
  const terminal = useScreenKey('Terminal')
  return <><Page name="Direct" key={direct} /><Page name="Terminal" key={terminal} /></>
}

function App() {
  const [session, setSession] = useState({ host: lan, token: 't', hosts: [lan, vpn] })
  return <ConnectionGate session={session} onSessionChange={setSession} onSignOut={jest.fn()}><Pages /></ConnectionGate>
}

test('switching paired addresses remounts clients but not the current terminal', async () => {
  let change!: (state: AppStateStatus) => void
  const listener = jest.spyOn(AppState, 'addEventListener').mockImplementation((_name, callback) => {
    change = callback as typeof change
    return { remove: jest.fn() }
  })
  jest.mocked(connect).mockResolvedValueOnce({ host: lan, workspaces }).mockResolvedValueOnce({ host: vpn, workspaces })
  let view: ReactTestRenderer | undefined
  try {
    await act(async () => { view = create(<App />) })
    act(() => change('background'))
    await act(async () => change('active'))
    expect(mounted.mock.calls).toEqual([['Direct', lan], ['Terminal', lan], ['Direct', vpn]])
  } finally {
    act(() => view?.unmount())
    listener.mockRestore()
  }
})
