import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { FlatList } from 'react-native'
import { TandemeshClient } from '../src/lib/api'
import { notificationTarget } from '../src/lib/notificationTarget'
import { NotificationsScreen } from '../src/screens/NotificationsScreen'

const mockTranslate = (key: string) => key
const mockNavigate = jest.fn()
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: mockTranslate }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
jest.mock('../src/lib/SessionContext', () => ({
  useSession: () => ({ host: 'https://plane.invalid', token: '' }),
  useConnectivity: () => ({ reconnects: 0 }),
}))
jest.mock('../src/lib/WorkspaceContext', () => ({ useWorkspace: () => ({ workspace: { id: 'w1' } }) }))
jest.mock('../src/lib/RouterContext', () => ({ useRouter: () => ({ navigate: mockNavigate }) }))
jest.mock('../src/lib/useBadges', () => ({ useBadges: () => ({ refresh: jest.fn() }) }))

test('every link of the notification centre has its page', () => {
  expect(notificationTarget('/tasks/task_1')).toEqual({ name: 'TaskDetail', id: 'task_1' })
  expect(notificationTarget('/runs/run_1')).toEqual({ name: 'RunDetail', id: 'run_1' })
  expect(notificationTarget('/sessions?scope=all&session=ses_1')).toEqual({ name: 'SessionDetail', id: 'ses_1' })
  expect(notificationTarget('/conversations?terminal=term_1')).toEqual({ name: 'Terminal', id: 'term_1' })
  expect(notificationTarget('/machines/m1')).toBeUndefined()
  expect(notificationTarget()).toBeUndefined()
})

test('pressing a notification marks it read and opens its task', async () => {
  const item = { id: 'n1', type: 'run.succeeded', title: 'Fix the flaky test', link: '/tasks/task_1' }
  const answer = { notifications: [item] }
  jest.spyOn(TandemeshClient.prototype, 'notifications').mockResolvedValue(answer)
  const read = jest.spyOn(TandemeshClient.prototype, 'markNotificationRead').mockResolvedValue({ status: 'ok' })
  let view!: ReactTestRenderer
  await act(async () => { view = create(<NotificationsScreen />) })
  const row = view.root.findByType(FlatList).props.renderItem({ item })
  await act(async () => { row.props.onPress() })
  expect(read).toHaveBeenCalledWith('n1')
  expect(mockNavigate).toHaveBeenCalledWith('TaskDetail', { id: 'task_1' })
  act(() => view.unmount())
})
