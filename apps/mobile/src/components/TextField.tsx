import { useMemo } from 'react'
import { StyleSheet, Text, TextInput, View, type StyleProp, type TextInputProps, type TextStyle, type ViewStyle } from 'react-native'
import { useTheme, type ThemeColors } from '../lib/theme'

interface Props extends TextInputProps {
  label?: string
  // A line under the field on what to enter or where to find it.
  hint?: string
  style?: StyleProp<ViewStyle>
  inputStyle?: StyleProp<TextStyle>
}

/** A labelled text field with an optional hint, as forms across the app draw them. */
export function TextField({ label, hint, style, inputStyle, ...input }: Props) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <View style={style}>
      {label ? <Text style={styles.label}>{label}</Text> : null}
      <TextInput placeholderTextColor={colors.faint} {...input} style={[styles.input, inputStyle]} />
      {hint ? <Text style={styles.hint}>{hint}</Text> : null}
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    label: { color: c.fgSoft, fontSize: 14, fontWeight: '600', marginBottom: 8 },
    input: {
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
      color: c.fg,
      paddingHorizontal: 14,
      paddingVertical: 12,
      fontSize: 16,
    },
    hint: { color: c.faint, fontSize: 12, lineHeight: 17, marginTop: 6 },
  })
