import { useMemo, useState } from 'react'
import { StyleSheet, Text, TextInput, View, type StyleProp, type TextInputProps, type TextStyle, type ViewStyle } from 'react-native'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'

interface Props extends TextInputProps {
  label?: string
  // A line under the field on what to enter or where to find it.
  hint?: string
  style?: StyleProp<ViewStyle>
  inputStyle?: StyleProp<TextStyle>
}

/** A labelled text field with an optional hint, as forms across the app draw them. */
export function TextField({ label, hint, style, inputStyle, onFocus, onBlur, ...input }: Props) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [focused, setFocused] = useState(false)
  return (
    <View style={style}>
      {label ? <Text style={styles.label}>{label}</Text> : null}
      <TextInput
        placeholderTextColor={colors.faint}
        accessibilityLabel={label}
        {...input}
        onFocus={(event) => {
          setFocused(true)
          onFocus?.(event)
        }}
        onBlur={(event) => {
          setFocused(false)
          onBlur?.(event)
        }}
        style={[styles.input, input.multiline && styles.multiline, focused && styles.focused, inputStyle]}
      />
      {hint ? <Text style={styles.hint}>{hint}</Text> : null}
    </View>
  )
}

/** The edge every field shares, also for a button that opens a picker. */
export const fieldStyle = (c: ThemeColors) => ({
  minHeight: 40,
  borderRadius: 6,
  borderWidth: 1,
  borderColor: c.line2,
  backgroundColor: c.panel,
  paddingHorizontal: 10,
})

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    label: { color: c.muted, fontSize: font.sm, marginBottom: 6 },
    input: { ...fieldStyle(c), color: c.fg, paddingVertical: 8, fontSize: font.base },
    multiline: { minHeight: 80, textAlignVertical: 'top' },
    focused: { borderColor: c.faint },
    hint: { color: c.faint, fontSize: font.xs, lineHeight: 16, marginTop: 6 },
  })
