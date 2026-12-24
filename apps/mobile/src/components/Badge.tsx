import { StyleSheet, Text, type StyleProp, type TextStyle } from 'react-native'
import { font } from '../lib/font'
import { tint, useTheme } from '../lib/theme'

export type BadgeVariant = 'secondary' | 'outline' | 'accent' | 'info' | 'ok' | 'warn' | 'err'

/** A word or two about the thing beside it, as web/src/components/ui/badge.tsx. */
export function Badge({ label, variant = 'secondary', style }: { label: string; variant?: BadgeVariant; style?: StyleProp<TextStyle> }) {
  const { colors } = useTheme()
  const tone =
    variant === 'secondary'
      ? { color: colors.muted, borderColor: 'transparent', backgroundColor: colors.panel2 }
      : variant === 'outline'
        ? { color: colors.muted, borderColor: colors.line2 }
        : variant === 'accent'
          ? { color: colors.accent2, borderColor: 'transparent', backgroundColor: tint(colors.accent, 0.1) }
          : { color: colors[variant], borderColor: tint(colors[variant], 0.3), backgroundColor: tint(colors[variant], 0.1) }
  return <Text style={[styles.badge, tone, style]} numberOfLines={1}>{label}</Text>
}

const styles = StyleSheet.create({
  badge: {
    alignSelf: 'center',
    overflow: 'hidden',
    borderWidth: 1,
    borderRadius: 4,
    paddingHorizontal: 6,
    paddingVertical: 1,
    fontSize: font.xs,
  },
})
