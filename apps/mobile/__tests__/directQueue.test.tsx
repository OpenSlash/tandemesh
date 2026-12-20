import { act, create } from 'react-test-renderer'
import { useDirectQueue } from '../src/lib/useDirectQueue'

test('waits for a matching acknowledgement and never replays a lost request', () => {
  const set = jest.fn()
  let queue!: ReturnType<typeof useDirectQueue>
  function Panel() {
    queue = useDirectQueue(set)
    return null
  }
  const send = jest.fn()
  const socket = { send, readyState: WebSocket.OPEN } as unknown as WebSocket
  act(() => { create(<Panel />) })
  act(() => {
    queue.receive('direct-queue', { items: [] })
    queue.receive('control', { action: 'lease' })
  })
  act(() => { queue.add(socket, 'one'); queue.add(socket, 'one') })
  expect(send).toHaveBeenCalledTimes(1)
  const { id } = JSON.parse(send.mock.calls[0][0]).payload
  const items = [{ id, text: 'one', state: 'queued' }]
  act(() => { queue.receive('direct-queue', { items, ack: 'other' }) })
  expect(set).not.toHaveBeenCalled()
  act(() => { queue.receive('direct-queue', { items, ack: id }) })
  expect(set.mock.calls[0][0]('one')).toBe('')
  expect(set.mock.calls[0][0]('modified draft')).toBe('modified draft')
  act(() => queue.remove(socket, queue.items![0]))
  expect(JSON.parse(send.mock.calls[1][0]).payload.operation).toBe('cancel')
  act(() => queue.add(socket, 'two'))
  act(() => queue.reset())
  expect(queue.notice).toBe('live.qCheck')
  expect(queue.items).toBeUndefined()
  expect(send).toHaveBeenCalledTimes(3)
})
