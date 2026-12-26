import { act, create } from 'react-test-renderer'
import { Text } from 'react-native'
import { Row } from '../src/components/ui/row'

function titleClass(unread?: boolean) {
  let tree!: ReturnType<typeof create>
  act(() => {
    tree = create(<Row title="Fix the flaky test" unread={unread} />)
  })
  const { className } = tree.root.findByType(Text).props as { className: string }
  act(() => tree.unmount())
  return className
}

test('an unread title is bold', () => {
  expect(titleClass(true)).toContain('font-semibold')
})

test('a read title is grey and not bold', () => {
  expect(titleClass(false)).toContain('text-muted')
  expect(titleClass(false)).not.toContain('font-semibold')
})

test('a row that does not track reading looks as usual', () => {
  expect(titleClass()).not.toContain('text-muted')
  expect(titleClass()).not.toContain('font-semibold')
})
