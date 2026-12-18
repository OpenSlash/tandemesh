import { useMemo } from 'react'
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native'
import { Check } from 'lucide-react-native'
import { DIALOG_WIDTH } from '../lib/layout'
import { useTheme, type ThemeColors } from '../lib/theme'
import { Modal } from './Modal'

export type SheetOption = { key: string; label: string; disabled?: boolean; selected?: boolean }
export type SheetGroup = { label?: string; options: SheetOption[] }

/** A choice from a short list, the phone's stand-in for the web's select. */
export function OptionSheet({ title, groups, onPick, onClose }: {
  title: string
  groups: SheetGroup[]
  onPick: (key: string) => void
  onClose: () => void
}) {
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return (
    <Modal visible transparent animationType="fade" onRequestClose={onClose}>
      <View style={styles.backdrop}>
        <Pressable style={StyleSheet.absoluteFill} onPress={onClose} />
        <View style={styles.dialog}>
          <Text style={styles.title}>{title}</Text>
          <ScrollView contentContainerStyle={styles.body}>
            {groups.map((group, index) =>
              group.options.length === 0 ? null : (
                <View key={group.label ?? index}>
                  {group.label ? <Text style={styles.group}>{group.label}</Text> : null}
                  {group.options.map((option) => (
                    <Pressable
                      key={option.key}
                      disabled={option.disabled}
                      onPress={() => onPick(option.key)}
                      style={({ pressed }) => [styles.option, pressed && styles.pressed, option.disabled && !option.selected && styles.disabled]}
                    >
                      <Text style={styles.optionText} numberOfLines={1}>{option.label}</Text>
                      {option.selected ? <Check size={15} color={colors.accent2} /> : null}
                    </Pressable>
                  ))}
                </View>
              ),
            )}
          </ScrollView>
        </View>
      </View>
    </Modal>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    backdrop: { flex: 1, backgroundColor: 'rgba(0,0,0,0.55)', justifyContent: 'center', padding: 20 },
    dialog: { ...DIALOG_WIDTH, maxHeight: '75%', borderRadius: 12, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, paddingVertical: 14 },
    title: { color: c.fg, fontSize: 16, fontWeight: '600', paddingHorizontal: 18, marginBottom: 6 },
    body: { paddingBottom: 4 },
    group: { color: c.muted, fontSize: 10.5, fontWeight: '600', letterSpacing: 0.6, textTransform: 'uppercase', paddingHorizontal: 18, paddingTop: 12, paddingBottom: 4 },
    option: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 8, paddingHorizontal: 18, paddingVertical: 11 },
    optionText: { color: c.fg, fontSize: 14, flexShrink: 1 },
    pressed: { backgroundColor: c.panel2 },
    disabled: { opacity: 0.4 },
  })
