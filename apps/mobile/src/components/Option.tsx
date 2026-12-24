import { useMemo, type ReactNode } from 'react'
import { Pressable, StyleSheet, Text, View } from 'react-native'
import { Check } from 'lucide-react-native'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'

interface Props {
  label: string
  detail?: string
  detailLines?: number
  leading?: ReactNode
  trailing?: ReactNode
  /** Leave out for a row that only acts; a row to choose from says whether it is chosen. */
  selected?: boolean
  disabled?: boolean
  onPress: () => void
}

/** One row of a dialog or menu, with a check on the current choice. */
export function Option({ label, detail, detailLines = 1, leading, trailing, selected, disabled, onPress }: Props) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <Pressable
      accessibilityRole={selected === undefined ? 'button' : 'radio'}
      accessibilityState={selected === undefined ? { disabled: Boolean(disabled) } : { checked: selected, disabled: Boolean(disabled) }}
      disabled={disabled}
      onPress={onPress}
      style={({ pressed }) => [styles.row, pressed && styles.pressed, disabled && !selected && styles.disabled]}
    >
      {leading}
      <View style={styles.body}>
        <Text style={[styles.label, selected && styles.current]} numberOfLines={1}>{label}</Text>
        {detail ? <Text style={styles.detail} numberOfLines={detailLines}>{detail}</Text> : null}
      </View>
      {trailing}
      {selected ? <Check size={16} color={colors.fg} /> : null}
    </Pressable>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    row: { flexDirection: 'row', alignItems: 'center', gap: 10, minHeight: 44, paddingHorizontal: 16, paddingVertical: 8 },
    pressed: { backgroundColor: c.panel2 },
    disabled: { opacity: 0.5 },
    body: { flex: 1, minWidth: 0 },
    label: { color: c.fg, fontSize: font.base },
    current: { fontWeight: '600' },
    detail: { color: c.muted, fontSize: font.xs, marginTop: 2 },
  })
