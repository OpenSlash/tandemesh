import type { ComponentProps } from 'react'
import { View, type StyleProp, type TextInput, type ViewStyle } from 'react-native'
import { Input, Textarea } from './input'
import { Text } from './text'

interface Props extends Omit<ComponentProps<typeof TextInput>, 'style'> {
  label?: string
  // A line under the field on what to enter or where to find it.
  hint?: string
  style?: StyleProp<ViewStyle>
}

/** A labelled text field with an optional hint; `className` is the input's. */
export function TextField({ label, hint, style, multiline, ...input }: Props) {
  const Field = multiline ? Textarea : Input
  return (
    <View style={style}>
      {label ? <Text className="mb-1.5 text-sm text-muted">{label}</Text> : null}
      <Field accessibilityLabel={label} {...input} />
      {hint ? <Text className="mt-1.5 text-xs leading-4 text-dim">{hint}</Text> : null}
    </View>
  )
}
