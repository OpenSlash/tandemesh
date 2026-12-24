import { useMemo } from 'react'
import { Pressable, StyleSheet, Text, View, type StyleProp, type ViewStyle } from 'react-native'
import { Check } from 'lucide-react-native'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'

interface Props {
  checked: boolean
  onChange: (checked: boolean) => void
  label: string
  detail?: string
  /** A quiet one-line choice inside a toolbar. */
  small?: boolean
  disabled?: boolean
  style?: StyleProp<ViewStyle>
}

/** A labelled check box; the whole row can be tapped. */
export function Checkbox({ checked, onChange, label, detail, small, disabled, style }: Props) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <Pressable
      accessibilityRole="checkbox"
      accessibilityState={{ checked, disabled: Boolean(disabled) }}
      disabled={disabled}
      hitSlop={small ? 8 : undefined}
      onPress={() => onChange(!checked)}
      style={[styles.row, small && styles.rowSmall, disabled && styles.disabled, style]}
    >
      <View style={[styles.box, !small && styles.boxBeside, checked && styles.boxChecked]}>
        {checked ? <Check size={11} color={colors.bg} strokeWidth={3} /> : null}
      </View>
      <View style={styles.body}>
        <Text style={small ? styles.labelSmall : styles.label} numberOfLines={small ? 1 : undefined}>{label}</Text>
        {detail ? <Text style={styles.detail}>{detail}</Text> : null}
      </View>
    </Pressable>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    row: { flexDirection: 'row', alignItems: 'flex-start', gap: 10, paddingVertical: 6 },
    rowSmall: { alignItems: 'center', gap: 6, paddingVertical: 4 },
    disabled: { opacity: 0.5 },
    box: { width: 16, height: 16, borderRadius: 4, borderWidth: 1, borderColor: c.faint, alignItems: 'center', justifyContent: 'center' },
    // Level with the first line of the label.
    boxBeside: { marginTop: 1 },
    boxChecked: { backgroundColor: c.fg, borderColor: c.fg },
    body: { flexShrink: 1, minWidth: 0 },
    label: { color: c.fg, fontSize: font.base },
    labelSmall: { color: c.muted, fontSize: font.xs },
    detail: { color: c.muted, fontSize: font.xs, lineHeight: 16, marginTop: 2 },
  })
