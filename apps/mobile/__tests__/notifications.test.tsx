import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { TandemeshClient } from '../src/lib/api'
import { notificationTarget } from '../src/lib/notificationTarget'
import { NotificationsScreen } from '../src/screens/NotificationsScreen'

const mockTranslate = (key: string) => key
const mockNavigate = jest.fn()
const mockReload = jest.fn(() => Promise.resolve())
const mockNotifications = jest.fn(() => Promise.resolve({ notifications: [] }))
const mockItem = { id: 'n1', workspaceId: 'w1', type: 'run.succeeded', title: 'Fix the flaky test', link: '/tasks/task_1', createdAt: '' }
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: mockTranslate }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
jest.mock('../src/lib/SessionContext', () => ({
  useSession: () => ({ host: 'https://plane.invalid', token: '' }),
}))
jest.mock('../src/components/WorkLists', () => ({
  useList: (_: unknown, load: (from: unknown) => unknown) => {
    void load({ notifications: mockNotifications })
    return { items: [mockItem], setItems: jest.fn(), reload: mockReload }
  },
  ListView: 'ListView',
  shortTime: () => '',
  useWorkspaceName: () => () => 'Demo',
}))
jest.mock('../src/components/ui/button', () => ({ Button: 'Button' }))
jest.mock('../src/components/ui/segmented', () => ({ Segmented: 'Segmented' }))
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

async function show() {
  let view!: ReactTestRenderer
  await act(async () => { view = create(<NotificationsScreen />) })
  return { view, find: (type: string) => view.root.find((node) => (node.type as unknown) === type) }
}

test('pressing a notification marks it read and opens its task', async () => {
  const read = jest.spyOn(TandemeshClient.prototype, 'markNotificationRead').mockResolvedValue({ status: 'read' })
  const { view, find } = await show()
  await act(async () => { find('ListView').props.render(mockItem).props.onPress() })
  expect(read).toHaveBeenCalledWith('n1')
  expect(mockNavigate).toHaveBeenCalledWith('TaskDetail', { id: 'task_1' })
  act(() => view.unmount())
})

test('unread comes first, all is a press away, and all can be marked read', async () => {
  const readAll = jest.spyOn(TandemeshClient.prototype, 'markAllNotificationsRead').mockResolvedValue({ status: 'ok' })
  const { view, find } = await show()
  expect(mockNotifications).toHaveBeenLastCalledWith(true)
  await act(async () => { find('Button').props.onPress() })
  expect(readAll).toHaveBeenCalled()
  expect(mockReload).toHaveBeenCalled()
  act(() => find('Segmented').props.onChange('all'))
  expect(mockNotifications).toHaveBeenLastCalledWith(false)
  act(() => view.unmount())
})
