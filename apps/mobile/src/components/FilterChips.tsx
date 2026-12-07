import { useMemo } from 'react'
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native'
import { useTheme, type ThemeColors } from '../lib/theme'

export interface Chip<T extends string> {
  key: T
  label: string
  count?: number
}

/** A row of filter chips, scrolling sideways when it does not fit. */
export function FilterChips<T extends string>({ items, value, onChange }: { items: Chip<T>[]; value: T; onChange: (key: T) => void }) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} style={styles.scroll} contentContainerStyle={styles.row}>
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
    scroll: { flexGrow: 0 },
    row: { gap: 6, paddingHorizontal: 16, paddingTop: 12, paddingBottom: 2 },
    chip: { borderRadius: 6, borderWidth: 1, borderColor: c.line2, paddingHorizontal: 10, paddingVertical: 6 },
    active: { backgroundColor: c.panel2 },
    text: { color: c.muted, fontSize: 11 },
    activeText: { color: c.fg },
  })

/** Switches between the views of one tab, like the web's tab strip. */
export function Segmented<T extends string>({ items, value, onChange }: { items: Chip<T>[]; value: T; onChange: (key: T) => void }) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeSegmentStyles(colors), [colors])
  return (
    <View style={styles.bar}>
      {items.map((item) => (
        <Pressable key={item.key} style={[styles.item, value === item.key && styles.active]} onPress={() => onChange(item.key)}>
          <Text style={[styles.text, value === item.key && styles.activeText]} numberOfLines={1}>
            {item.count ? `${item.label} · ${item.count}` : item.label}
          </Text>
        </Pressable>
      ))}
    </View>
  )
}

const makeSegmentStyles = (c: ThemeColors) =>
  StyleSheet.create({
    bar: {
      flexDirection: 'row',
      marginHorizontal: 16,
      marginTop: 12,
      padding: 2,
      borderRadius: 8,
      borderWidth: 1,
      borderColor: c.line,
      backgroundColor: c.panel,
    },
    item: { flex: 1, alignItems: 'center', borderRadius: 6, paddingVertical: 7 },
    active: { backgroundColor: c.panel2 },
    text: { color: c.muted, fontSize: 12, fontWeight: '500' },
    activeText: { color: c.fg },
  })
