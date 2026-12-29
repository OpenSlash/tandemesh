import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { TaskReview } from '../src/components/TaskReview'
import { TandemeshClient, type Run, type Task } from '../src/lib/api'

const mockTranslate = (key: string) => key
const mockNavigate = jest.fn()
const mockRefresh = jest.fn()
jest.mock('../src/lib/i18n', () => ({ useI18n: () => ({ t: mockTranslate }) }))
jest.mock('../src/lib/theme', () => ({ useTheme: () => ({ colors: {} }) }))
jest.mock('../src/lib/SessionContext', () => ({ useSession: () => ({ host: 'https://plane.invalid', token: '' }) }))
jest.mock('../src/lib/RouterContext', () => ({ useRouter: () => ({ navigate: mockNavigate }) }))
jest.mock('../src/lib/useAgentName', () => ({ useAgentName: () => (id: string) => id }))
jest.mock('../src/lib/useBadges', () => ({ useBadges: () => ({ refresh: mockRefresh }) }))
jest.mock('../src/components/ui/button', () => ({ Button: 'Button' }))
jest.mock('../src/components/ui/text-field', () => ({ TextField: 'TextField' }))

const task = { id: 't1', title: 'Fix', status: 'open', updatedAt: '', execution: { state: 'to_review', since: '' } } as Task
const run = (id: string, agentId: string, role: string, createdAt: string) =>
  ({ id, agentId, role, createdAt, status: 'succeeded', diffStat: { files: 1, additions: 2, deletions: 3 } }) as Run
const runs = [run('r1', 'maker', 'implementer', '2026-01-01'), run('r2', 'lead', 'lead', '2026-01-02')]

let view: ReactTestRenderer | undefined
const onDone = jest.fn()
const show = (shown: Task) => act(() => { view = create(<TaskReview task={shown} runs={runs} onDone={onDone} />) })
const button = (index: number) => view!.root.findAll((node) => (node.type as unknown) === 'Button')[index]
const field = () => view!.root.find((node) => (node.type as unknown) === 'TextField')

afterEach(() => {
  act(() => view?.unmount())
  view = undefined
  jest.restoreAllMocks()
  onDone.mockClear()
  mockRefresh.mockClear()
})

test('shows nothing while no work waits for review', () => {
  show({ ...task, execution: { state: 'running', since: '' } })
  expect(view!.toJSON()).toBeNull()
})

test('opens the latest changes and marks the task done', async () => {
  const patch = jest.spyOn(TandemeshClient.prototype, 'patchTask').mockResolvedValue(task)
  show(task)
  act(() => button(0).props.onPress())
  expect(mockNavigate).toHaveBeenCalledWith('Diff', { id: 'r2' })
  await act(async () => { button(2).props.onPress() })
  expect(patch).toHaveBeenCalledWith('t1', 'done')
  expect(mockRefresh).toHaveBeenCalled()
  expect(onDone).toHaveBeenCalled()
})

test("sends a group's work back to the member who made it, and never drops a note", async () => {
  const send = jest.spyOn(TandemeshClient.prototype, 'commentAndStart').mockResolvedValue({ run: runs[0] })
  show({ ...task, assigneeGroupId: 'g1' })
  expect(button(1).props.disabled).toBe(true)
  act(() => field().props.onChangeText(' Use the other file '))
  expect(button(2).props.disabled).toBe(true)
  await act(async () => { button(1).props.onPress() })
  expect(send).toHaveBeenCalledWith('t1', 'Use the other file', false, 'maker')
  expect(field().props.value).toBe('')
})

test.each([
  ['handed back', { state: 'needs_you', reason: 'handed_back' }],
  ['skipped', { state: 'skipped' }],
] as const)('a task the agent %s says why and can be closed', async (_name, execution) => {
  const patch = jest.spyOn(TandemeshClient.prototype, 'patchTask').mockResolvedValue(task)
  show({ ...task, execution: { ...execution, note: 'A requirement, not a bug', since: '' } })
  const texts = view!.root.findAll((node) => typeof node.props.children === 'string').map((node) => node.props.children as string)
  expect(texts).toContain('review.agentSaid')
  await act(async () => { button(2).props.onPress() })
  expect(patch).toHaveBeenCalledWith('t1', 'done')
})
