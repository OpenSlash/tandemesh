import { readableWorkId, shortWorkId } from '../src/lib/utils'

test.each([
  ['auto_01M9T089VQ98S93NWGS0GDVBRE@ws_01M8R1YCW3EJ4VKVTK5WK3KF4N', ''],
  ['auto_01M9T089VQ98S93NWGS0GDVBRE', ''],
  ['ses_01M8X4MAABCDEFGHJKMNPQRSTV', ''],
  ['ws_default', ''],
  ['tsk_01M9EX7DABCDEFGHJKMNPQRSTV', 'PQRSTV'],
  ['12', '12'],
  ['remote-smoke-1', 'remote-smoke-1'],
  ['03e1b05c-53ef-44ca-9b0e-bd7ff890ca3d', '03e1b05c-53ef-44ca-9b0e-bd7ff890ca3d'],
])('readableWorkId(%s)', (id, want) => {
  expect(readableWorkId(id)).toBe(want)
})

test('a UUID is shortened to its first part on a line', () => {
  expect(shortWorkId('03e1b05c-53ef-44ca-9b0e-bd7ff890ca3d')).toBe('03e1b05c')
  expect(shortWorkId('auto_01M9T089VQ98S93NWGS0GDVBRE')).toBe('')
})
