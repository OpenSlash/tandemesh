import { useMemo, useState } from 'react'
import { Modal, Pressable, StyleSheet, Text, View } from 'react-native'
import { Check, ChevronDown } from 'lucide-react-native'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useTheme, type ThemeColors } from '../lib/theme'
import { useTopInset } from './Screen'

/**
 * The current workspace as a row of its own above the top bar of the tabs that follow it
 * (Tasks and Agents); Direct and the assistant span every workspace and do not show it.
 */
export function WorkspaceBar() {
  const { workspace, workspaces, selectWorkspace } = useWorkspace()
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [open, setOpen] = useState(false)

  return (
    <>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={`${t('settings.workspace')}: ${workspace.name}`}
        style={({ pressed }) => [styles.bar, pressed && styles.pressed]}
        onPress={() => setOpen(true)}
      >
        <View style={styles.avatar}>
          <Text style={styles.initial}>{initial(workspace.name)}</Text>
        </View>
        <Text style={styles.label}>{t('settings.workspace')}</Text>
        <Text style={styles.name} numberOfLines={1}>{workspace.name}</Text>
        <ChevronDown size={16} color={colors.muted} />
      </Pressable>
      <Modal visible={open} transparent animationType="fade" onRequestClose={() => setOpen(false)}>
        <Pressable style={styles.backdrop} onPress={() => setOpen(false)}>
          <Sheet>
            <Text style={styles.heading}>{t('settings.workspace')}</Text>
            {workspaces.map((item) => {
              const current = item.id === workspace.id
              return (
                <Pressable
                  key={item.id}
                  style={({ pressed }) => [styles.option, pressed && styles.pressed]}
                  onPress={() => {
                    selectWorkspace(item.id)
                    setOpen(false)
                  }}
                >
                  <View style={[styles.avatar, styles.optionAvatar]}>
                    <Text style={styles.initial}>{initial(item.name)}</Text>
                  </View>
                  <Text style={[styles.optionText, current && styles.optionCurrent]} numberOfLines={1}>{item.name}</Text>
                  {current ? <Check size={17} color={colors.fg} /> : null}
                </Pressable>
              )
            })}
          </Sheet>
        </Pressable>
      </Modal>
    </>
  )
}

// The sheet opens from the top, under the row that opened it.
function Sheet({ children }: { children: React.ReactNode }) {
  const top = useTopInset()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  return <View style={[styles.sheet, { marginTop: top + 44 }]}>{children}</View>
}

function initial(name: string) {
  return (name.trim()[0] ?? '?').toUpperCase()
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    bar: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      height: 40,
      paddingHorizontal: 16,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: c.line,
      backgroundColor: c.panel,
    },
    label: { color: c.muted, fontSize: 12 },
    name: { flex: 1, color: c.fg, fontSize: 14, fontWeight: '600' },
    avatar: {
      width: 22,
      height: 22,
      borderRadius: 6,
      alignItems: 'center',
      justifyContent: 'center',
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
    },
    pressed: { opacity: 0.7 },
    initial: { color: c.fg, fontSize: 11, fontWeight: '700' },
    backdrop: { flex: 1, backgroundColor: 'rgba(0,0,0,0.45)', paddingHorizontal: 10 },
    sheet: {
      borderRadius: 12,
      borderWidth: 1,
      borderColor: c.line,
      backgroundColor: c.panel,
      paddingVertical: 6,
    },
    heading: { color: c.muted, fontSize: 11, fontWeight: '600', letterSpacing: 0.6, textTransform: 'uppercase', paddingHorizontal: 14, paddingVertical: 8 },
    option: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 14, paddingVertical: 10 },
    optionAvatar: { width: 26, height: 26 },
    optionText: { flex: 1, color: c.fgSoft, fontSize: 15 },
    optionCurrent: { color: c.fg, fontWeight: '600' },
  })
