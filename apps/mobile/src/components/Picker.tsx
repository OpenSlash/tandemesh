import { useMemo, useState, type ReactNode } from 'react'
import { Pressable, StyleSheet, Text, View } from 'react-native'
import { Check, ChevronDown } from 'lucide-react-native'
import { useTheme, type ThemeColors } from '../lib/theme'

export interface PickerOption {
  value: string
  label: string
  icon?: ReactNode
  hint?: string
  trailing?: ReactNode
  disabled?: boolean
}

/**
 * The app's dropdown, drawn like web/src/components/ui/select.tsx: the choice
 * with its icon, hint and trailing mark, then a chevron. The list opens below
 * it in place, since a dialog on iOS cannot open another layer over itself.
 */
export function Picker({ value, options, onChange, placeholder, label, disabled, empty }: {
  value: string
  options: PickerOption[]
  onChange: (value: string) => void
  placeholder?: string
  /** What is chosen here, for screen readers. */
  label?: string
  disabled?: boolean
  /** Shown in the open list when there is nothing to choose. */
  empty?: string
}) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [open, setOpen] = useState(false)
  const selected = options.find((option) => option.value === value)
  return (
    <View style={styles.root}>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={[label, selected?.label ?? placeholder].filter(Boolean).join(', ')}
        accessibilityState={{ expanded: open, disabled: Boolean(disabled) }}
        disabled={disabled}
        onPress={() => setOpen((current) => !current)}
        style={({ pressed }) => [styles.field, pressed && styles.pressed, disabled && styles.disabled]}
      >
        {selected?.icon}
        <Text style={[styles.label, !selected && styles.placeholder]} numberOfLines={1}>
          {selected?.label ?? placeholder ?? ''}
        </Text>
        {selected?.hint ? <Text style={styles.hint} numberOfLines={1}>{selected.hint}</Text> : null}
        {selected?.trailing}
        <ChevronDown size={15} color={colors.muted} style={[styles.chevron, open && styles.flipped]} />
      </Pressable>
      {open && (
        <View style={styles.menu}>
          {options.map((option) => {
            const active = option.value === value
            return (
              <Pressable
                key={option.value}
                accessibilityRole="radio"
                accessibilityState={{ checked: active, selected: active, disabled: Boolean(option.disabled) }}
                disabled={option.disabled}
                onPress={() => {
                  onChange(option.value)
                  setOpen(false)
                }}
                style={({ pressed }) => [styles.option, (pressed || active) && styles.highlight, option.disabled && styles.disabled]}
              >
                {option.icon}
                <Text style={styles.label} numberOfLines={1}>{option.label}</Text>
                {option.hint ? <Text style={styles.hint} numberOfLines={1}>{option.hint}</Text> : null}
                {option.trailing}
                <View style={styles.check}>{active ? <Check size={14} color={colors.accent2} /> : null}</View>
              </Pressable>
            )
          })}
          {options.length === 0 && empty ? <Text style={styles.empty}>{empty}</Text> : null}
        </View>
      )}
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    root: { gap: 4 },
    field: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      minHeight: 40,
      borderRadius: 6,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel,
      paddingHorizontal: 10,
    },
    pressed: { backgroundColor: c.panel2 },
    disabled: { opacity: 0.5 },
    label: { flexShrink: 1, color: c.fg, fontSize: 13 },
    placeholder: { color: c.muted },
    hint: { flexShrink: 2, color: c.muted, fontSize: 11.5 },
    chevron: { marginLeft: 'auto' },
    flipped: { transform: [{ rotate: '180deg' }] },
    menu: { borderRadius: 6, borderWidth: 1, borderColor: c.line2, backgroundColor: c.panel, paddingVertical: 4 },
    option: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 40, paddingHorizontal: 10 },
    highlight: { backgroundColor: c.panel2 },
    check: { width: 14, marginLeft: 'auto' },
    empty: { color: c.muted, fontSize: 12, paddingHorizontal: 10, paddingVertical: 8 },
  })
