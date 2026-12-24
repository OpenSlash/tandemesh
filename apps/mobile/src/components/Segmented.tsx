import { useMemo } from 'react'
import { Pressable, StyleSheet, Text, View } from 'react-native'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'

/** Picks one of a few short options, as web/src/components/ui/segmented.tsx; wraps when they do not fit. */
export function Segmented<T extends string>({ items, value, onChange, label }: {
  items: { key: T; label: string }[]
  value: T
  onChange: (key: T) => void
  label?: string
}) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <View accessibilityRole="radiogroup" accessibilityLabel={label} style={styles.group}>
      {items.map((item) => {
        const active = item.key === value
        return (
          <Pressable
            key={item.key}
            accessibilityRole="radio"
            accessibilityState={{ checked: active }}
            style={[styles.item, active && styles.active]}
            onPress={() => onChange(item.key)}
          >
            <Text style={[styles.text, active && styles.activeText]} numberOfLines={1}>{item.label}</Text>
          </Pressable>
        )
      })}
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    group: { flexDirection: 'row', flexWrap: 'wrap', alignSelf: 'flex-start', gap: 2, borderRadius: 6, borderWidth: 1, borderColor: c.line2, padding: 2 },
    item: { minHeight: 32, justifyContent: 'center', borderRadius: 4, paddingHorizontal: 12 },
    active: { backgroundColor: c.panel2 },
    text: { color: c.muted, fontSize: font.sm },
    activeText: { color: c.fg, fontWeight: '500' },
  })
