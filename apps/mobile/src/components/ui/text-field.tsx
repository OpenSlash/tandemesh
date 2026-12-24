import type { ComponentProps } from 'react'
import { View, type TextInput } from 'react-native'
import { Input, Textarea } from './input'
import { Text } from './text'

interface Props extends Omit<ComponentProps<typeof TextInput>, 'style'> {
  label?: string
  // A line under the field on what to enter or where to find it.
  hint?: string
  /** For the field with its label and hint; `className` is the input's. */
  containerClassName?: string
}

/** A labelled text field with an optional hint. */
export function TextField({ label, hint, containerClassName, multiline, ...input }: Props) {
  const Field = multiline ? Textarea : Input
  return (
    <View className={containerClassName}>
      {label ? <Text className="mb-1.5 text-sm text-muted">{label}</Text> : null}
      <Field accessibilityLabel={label} {...input} />
      {hint ? <Text className="mt-1.5 text-xs leading-4 text-dim">{hint}</Text> : null}
    </View>
  )
}
