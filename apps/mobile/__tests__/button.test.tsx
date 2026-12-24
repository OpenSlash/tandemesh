import { act, create, type ReactTestRenderer } from 'react-test-renderer'
import { ActivityIndicator } from 'react-native'
import { Button } from '../src/components/ui/button'
import { Text } from '../src/components/ui/text'

const render = async (props: { loading?: boolean; disabled?: boolean }) => {
  let tree!: ReactTestRenderer
  const onPress = jest.fn()
  await act(async () => { tree = create(<Button {...props} onPress={onPress}><Text>Start</Text></Button>) })
  const host = tree.root.find((node) => typeof node.type === 'string' && node.props.accessibilityRole === 'button')
  await act(async () => { host.props.onClick({}) })
  return { onPress, state: host.props.accessibilityState, spinners: tree.root.findAllByType(ActivityIndicator).length }
}

test('a loading button shows a spinner and takes no presses', async () => {
  const { onPress, state, spinners } = await render({ loading: true })
  expect(spinners).toBe(1)
  expect(state).toMatchObject({ disabled: true, busy: true })
  expect(onPress).not.toHaveBeenCalled()
})

test('a button takes presses unless it is disabled', async () => {
  expect((await render({})).onPress).toHaveBeenCalledTimes(1)
  expect((await render({ disabled: true })).onPress).not.toHaveBeenCalled()
})
