import { useMemo, type ReactNode } from 'react'
import { Pressable, ScrollView, StyleSheet, Text } from 'react-native'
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
        <Pressable key={item.key} style={[styles.chip, value === item.key && styles.active]} onPress={() => onChange(item.key)}>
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
    text: { color: c.muted, fontSize: 11 },
    activeText: { color: c.fg },
  })

/**
 * Switches between the views of one tab, as the web's tab strip: text, with the current
 * one underlined. Fills the height of the top bar so the line sits on its bottom edge.
 */
export function Segmented<T extends string>({ items, value, onChange }: { items: Chip<T>[]; value: T; onChange: (key: T) => void }) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeSegmentStyles(colors), [colors])
  return (
    // Scrolls sideways rather than truncating when the labels outgrow a narrow phone.
    <ScrollView horizontal showsHorizontalScrollIndicator={false} style={styles.bar} contentContainerStyle={styles.items}>
      {items.map((item) => {
        const active = value === item.key
        return (
          <Pressable
            key={item.key}
            accessibilityRole="tab"
            accessibilityState={{ selected: active }}
            style={[styles.item, active && styles.active]}
            onPress={() => onChange(item.key)}
          >
            <Text style={[styles.text, active && styles.activeText]} numberOfLines={1}>
              {item.label}
            </Text>
            {item.count ? <Text style={styles.count}>{item.count}</Text> : null}
          </Pressable>
        )
      })}
    </ScrollView>
  )
}

const makeSegmentStyles = (c: ThemeColors) =>
  StyleSheet.create({
    bar: { flex: 1 },
    items: { flexGrow: 1, alignItems: 'stretch', gap: 18 },
    item: {
      flexShrink: 0,
      flexDirection: 'row',
      alignItems: 'center',
      gap: 4,
      borderBottomWidth: 2,
      borderBottomColor: 'transparent',
      paddingHorizontal: 2,
    },
    active: { borderBottomColor: c.accent2 },
    text: { color: c.muted, fontSize: 14, fontWeight: '500' },
    activeText: { color: c.fg, fontWeight: '600' },
    count: { color: c.muted, fontSize: 11, fontWeight: '600' },
  })
