import { useMemo, type ReactNode } from 'react'
import { Pressable, ScrollView, StyleSheet, Text } from 'react-native'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'

export interface Chip<T extends string> {
  key: T
  label: string
  count?: number
}

/** A row of filter chips, scrolling sideways when it does not fit. */
export function FilterChips<T extends string>({
  items,
  value,
  onChange,
  leading,
}: {
  items: Chip<T>[]
  value: T
  onChange: (key: T) => void
  // Something to put before the chips, such as a workspace picker.
  leading?: ReactNode
}) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} style={styles.scroll} contentContainerStyle={styles.row}>
      {leading}
      {items.map((item) => (
        <Pressable
          key={item.key}
          accessibilityRole="radio"
          accessibilityState={{ checked: value === item.key }}
          style={[styles.chip, value === item.key && styles.active]}
          onPress={() => onChange(item.key)}
        >
          <Text style={[styles.text, value === item.key && styles.activeText]}>
            {item.count ? `${item.label} · ${item.count}` : item.label}
          </Text>
        </Pressable>
      ))}
    </ScrollView>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    // A horizontal ScrollView may shrink by default; above a flex: 1 list that squeezes the chips.
    scroll: { flexGrow: 0, flexShrink: 0 },
    row: { alignItems: 'center', gap: 6, paddingHorizontal: 16, paddingVertical: 10 },
    chip: { borderRadius: 6, borderWidth: 1, borderColor: c.line2, paddingHorizontal: 10, paddingVertical: 6 },
    active: { backgroundColor: c.panel2 },
    text: { color: c.muted, fontSize: font.sm },
    activeText: { color: c.fg },
  })
