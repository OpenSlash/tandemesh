import { act, create } from 'react-test-renderer'
import { StyleSheet as RNStyleSheet } from 'react-native'
import { colorScheme, StyleSheet } from 'nativewind'
import { cssToReactNativeRuntime } from 'react-native-css-interop/css-to-rn'
import 'react-native-css-interop/dist/runtime/components' // Left out under Jest otherwise.
import postcss from 'postcss'
import tailwind from 'tailwindcss'
import resolveConfig from 'tailwindcss/resolveConfig'
import config from '../tailwind.config'
import { font } from '../src/lib/font'
import { light } from '../src/lib/palette'
import { cn } from '../src/lib/utils'
import { Text } from '../src/components/ui/text'

const { theme } = resolveConfig(config)

test('every palette color has a class, by the name the web uses', () => {
  const web = Object.keys(light).map((name) => (name === 'faint' ? 'dim' : name.replace(/[A-Z]/g, (letter) => `-${letter.toLowerCase()}`)))
  expect(Object.keys(theme.colors)).toEqual(expect.arrayContaining(web))
})

test('the only text sizes are the shared ones', () => {
  expect(theme.fontSize).toEqual(Object.fromEntries(Object.entries(font).map(([name, size]) => [name, `${size}px`])))
})

test('class names become styles, in the colors of the theme', async () => {
  const { css } = await postcss([tailwind({ ...config, content: [{ raw: 'text-err' }] })]).process('@tailwind base;@tailwind utilities;', { from: undefined })
  StyleSheet.registerCompiled(cssToReactNativeRuntime(css))
  let tree
  act(() => { tree = create(<Text className="text-err">No</Text>) })
  const color = () => RNStyleSheet.flatten(tree.root.find((node) => node.type === 'Text' && node.children[0] === 'No').props.style).color
  expect(color()).toBe('rgba(192, 53, 53, 1)')
  act(() => colorScheme.set('dark'))
  expect(color()).toBe('rgba(240, 106, 106, 1)')
})

test('a hairline keeps its width beside a color', () => {
  expect(cn('border-b-hairline border-line')).toBe('border-b-hairline border-line')
  expect(cn('border-b-2 border-b-hairline')).toBe('border-b-hairline')
})
