import { useMemo, type ReactNode } from 'react'
import { Pressable, StyleSheet, Text, View } from 'react-native'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'

interface Props {
  title: string
  // A line under the title: status, tags, who and when.
  meta?: ReactNode
  // An icon or dot before the title, in a fixed-width column so titles line up.
  leading?: ReactNode
  trailing?: ReactNode
  onPress?: () => void
  dim?: boolean
}

/**
 * One entry of a list, flat and divided by a hairline as on the web; lists do not use
 * cards. Lists pad nothing themselves: rows run edge to edge.
 */
export function Row({ title, meta, leading, trailing, onPress, dim }: Props) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <Pressable
      onPress={onPress}
      disabled={!onPress}
      style={({ pressed }) => [styles.row, pressed && styles.pressed, dim && styles.dim]}
    >
      {leading !== undefined ? <View style={styles.leading}>{leading}</View> : null}
      <View style={styles.body}>
        <Text style={styles.title} numberOfLines={2}>{title}</Text>
        {meta ? <View style={styles.meta}>{meta}</View> : null}
      </View>
      {trailing}
    </Pressable>
  )
}

/** Muted text for a row's meta line. */
export function MetaText({ children }: { children: ReactNode }) {
  const { colors } = useTheme()
  return (
    <Text style={[metaText.text, { color: colors.faint }]} numberOfLines={1}>
      {children}
    </Text>
  )
}

/** The small grey label above a group of rows. */
export function SectionHeader({ children, trailing }: { children: ReactNode; trailing?: ReactNode }) {
  const { colors } = useTheme()
  return (
    <View style={[section.wrap, { backgroundColor: colors.bg }]}>
      {typeof children === 'string' ? <Text style={[section.text, { color: colors.muted }]} numberOfLines={1}>{children}</Text> : children}
      {trailing}
    </View>
  )
}

const metaText = StyleSheet.create({ text: { flexShrink: 1, fontSize: font.xs } })

const section = StyleSheet.create({
  wrap: { flexDirection: 'row', alignItems: 'center', gap: 6, paddingHorizontal: 16, paddingTop: 16, paddingBottom: 6 },
  text: { flexShrink: 1, fontSize: font.xs, fontWeight: '600', letterSpacing: 0.6, textTransform: 'uppercase' },
})

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    row: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 10,
      paddingHorizontal: 16,
      paddingVertical: 11,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: c.line,
      backgroundColor: c.bg,
    },
    pressed: { backgroundColor: c.panel2 },
    dim: { opacity: 0.55 },
    leading: { width: 18, alignItems: 'center' },
    body: { flex: 1, minWidth: 0 },
    title: { color: c.fg, fontSize: font.base, lineHeight: 20 },
    meta: { flexDirection: 'row', alignItems: 'center', gap: 8, marginTop: 3 },
  })
