import { useMemo, type ReactNode } from 'react'
import { ActivityIndicator, Pressable, StyleSheet, Text, type StyleProp, type ViewStyle } from 'react-native'
import { font } from '../lib/font'
import { tint, useTheme, type ThemeColors } from '../lib/theme'

export type ButtonVariant = 'primary' | 'secondary' | 'outline' | 'ghost' | 'danger'

interface Props {
  label: string
  onPress: () => void
  variant?: ButtonVariant
  // Web uses 28 and 32 px; touch needs more, so sm and md are 32 and 40.
  size?: 'sm' | 'md'
  disabled?: boolean
  loading?: boolean
  icon?: ReactNode
  style?: StyleProp<ViewStyle>
}

// Colours, radius and type follow web/src/components/ui/button.tsx.
export function Button({ label, onPress, variant = 'secondary', size = 'md', disabled, loading, icon, style }: Props) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const inactive = disabled || loading
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled: Boolean(inactive), busy: Boolean(loading) }}
      disabled={inactive}
      onPress={onPress}
      style={({ pressed }) => [
        styles.base,
        size === 'sm' ? styles.sm : styles.md,
        styles[variant],
        pressed && styles.pressed,
        inactive && styles.inactive,
        style,
      ]}
    >
      {loading ? <ActivityIndicator size="small" color={styles[`${variant}Text`].color} /> : icon}
      <Text style={[styles.text, size === 'sm' && styles.textSm, styles[`${variant}Text`]]} numberOfLines={1}>
        {label}
      </Text>
    </Pressable>
  )
}

/** A 36 pt square tap target for an icon in a header or beside a field. */
export function IconButton({ label, onPress, disabled, children }: { label: string; onPress: () => void; disabled?: boolean; children: ReactNode }) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled: Boolean(disabled) }}
      disabled={disabled}
      hitSlop={6}
      style={({ pressed }) => [iconStyles.icon, pressed && iconStyles.pressed, disabled && iconStyles.disabled]}
      onPress={onPress}
    >
      {children}
    </Pressable>
  )
}

const iconStyles = StyleSheet.create({
  icon: { width: 36, height: 36, alignItems: 'center', justifyContent: 'center' },
  pressed: { opacity: 0.6 },
  disabled: { opacity: 0.5 },
})

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    base: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'center',
      gap: 6,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: 'transparent',
    },
    sm: { minHeight: 32, paddingHorizontal: 10 },
    md: { minHeight: 40, paddingHorizontal: 14 },
    primary: { backgroundColor: c.action, borderColor: c.actionBorder },
    secondary: { backgroundColor: c.panel2, borderColor: c.line2 },
    outline: { borderColor: c.line2 },
    ghost: {},
    danger: { backgroundColor: tint(c.err, 0.15) },
    pressed: { opacity: 0.8 },
    inactive: { opacity: 0.5 },
    text: { fontSize: font.base, fontWeight: '500' },
    textSm: { fontSize: font.sm },
    primaryText: { color: c.actionFg },
    secondaryText: { color: c.fg },
    outlineText: { color: c.muted },
    ghostText: { color: c.muted },
    dangerText: { color: c.err },
  })
