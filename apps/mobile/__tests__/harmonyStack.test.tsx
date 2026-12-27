import { BackHandler, Keyboard } from 'react-native'
import { act, create } from 'react-test-renderer'
import { useStack } from '../src/navigation/useStack'

let current: ReturnType<typeof useStack>
function Probe() {
  current = useStack()
  return null
}
const names = () => current.stack.map((entry) => entry.name)

test('pages below the top one stay, and each goes back from itself', () => {
  const handlers = new Set<() => boolean | null | undefined>()
  jest.spyOn(BackHandler, 'addEventListener').mockImplementation((_event, handler) => {
    handlers.add(handler)
    return { remove: () => { handlers.delete(handler) } }
  })
  const dismiss = jest.spyOn(Keyboard, 'dismiss').mockImplementation(() => undefined)
  act(() => { create(<Probe />) })
  // On the first page the system back leaves the app.
  expect(handlers.size).toBe(0)

  act(() => current.router.navigate('TaskDetail', { id: 't1' }))
  const [task] = current.stack
  act(() => task.router.navigate('RunDetail', { id: 'r1' }))
  expect(names()).toEqual(['TaskDetail', 'RunDetail'])
  expect(current.stack[0]).toBe(task)
  expect(task.router.params).toEqual({ id: 't1' })
  expect(current.stack[1].router.params).toEqual({ id: 'r1' })
  expect(dismiss).toHaveBeenCalledTimes(2)

  expect(handlers.size).toBe(1)
  act(() => { [...handlers][0]() })
  expect(current.stack).toEqual([task])

  // A page that finishes late closes itself, not the one opened over it.
  act(() => task.router.navigate('Diff', { id: 'r1' }))
  act(() => task.router.back())
  expect(names()).toEqual(['Diff'])
})
