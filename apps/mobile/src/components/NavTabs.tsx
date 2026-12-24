import { useMemo, type ReactNode } from 'react'
import { Pressable, ScrollView, StyleSheet, Text } from 'react-native'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
import type { Chip } from './FilterChips'

interface Tab<T extends string> extends Chip<T> {
  icon?: (color: string) => ReactNode
}

/**
 * Switches between the views of one tab, as the web's tab strip: text, with the current
 * one underlined. Fills the height of the top bar so the line sits on its bottom edge.
 */
export function NavTabs<T extends string>({ items, value, onChange, disabled }: { items: Tab<T>[]; value: T; onChange: (key: T) => void; disabled?: boolean }) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    // Scrolls sideways rather than truncating when the labels outgrow a narrow phone.
    <ScrollView horizontal showsHorizontalScrollIndicator={false} style={styles.bar} contentContainerStyle={styles.items}>
      {items.map((item) => {
        const active = value === item.key
        return (
          <Pressable
            key={item.key}
            accessibilityRole="tab"
            accessibilityState={{ selected: active, disabled: Boolean(disabled) }}
            disabled={disabled}
            style={[styles.item, active && styles.active]}
            onPress={() => onChange(item.key)}
          >
            {item.icon?.(active ? colors.fg : colors.muted)}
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

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    bar: { flex: 1 },
    items: { flexGrow: 1, alignItems: 'stretch', gap: 18 },
    item: {
      flexShrink: 0,
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
      borderBottomWidth: 2,
      borderBottomColor: 'transparent',
      paddingHorizontal: 2,
    },
    active: { borderBottomColor: c.accent2 },
    text: { color: c.muted, fontSize: font.base, fontWeight: '500' },
    activeText: { color: c.fg, fontWeight: '600' },
    count: { color: c.muted, fontSize: font.xs, fontWeight: '600' },
  })
