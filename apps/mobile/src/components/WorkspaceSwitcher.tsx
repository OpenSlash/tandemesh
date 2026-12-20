import { useMemo, useState } from 'react'
import { Pressable, StyleSheet, Text, View } from 'react-native'
import { Modal } from './Modal'
import { Check, ChevronDown } from 'lucide-react-native'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useTheme, type ThemeColors } from '../lib/theme'
import { useTopInset } from './Screen'

/**
 * The current workspace, and the way to switch it, in the top bar of the tabs that follow
 * it (Tasks and Agents); Direct and the assistant span every workspace and do not show it.
 */
export function WorkspacePicker() {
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
        hitSlop={6}
        style={({ pressed }) => [styles.pill, pressed && styles.pressed]}
        onPress={() => setOpen(true)}
      >
        <View style={styles.avatar}>
          <Text style={styles.initial}>{initial(workspace.name)}</Text>
        </View>
        <View style={styles.titles}>
          <Text style={styles.label} numberOfLines={1}>{t('settings.workspace')}</Text>
          <Text style={styles.name} numberOfLines={1}>{workspace.name}</Text>
        </View>
        <ChevronDown size={15} color={colors.muted} strokeWidth={2} />
      </Pressable>
      <Modal visible={open} transparent animationType="fade" onRequestClose={() => setOpen(false)}>
        <Pressable
          accessible={false}
          style={styles.backdrop}
          onPress={() => setOpen(false)}
          onAccessibilityEscape={() => setOpen(false)}
        >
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
                    <Text style={[styles.initial, styles.optionInitial]}>{initial(item.name)}</Text>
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
  return <View style={[styles.sheet, { marginTop: top + 56 }]}>{children}</View>
}

function initial(name: string) {
  return (name.trim()[0] ?? '?').toUpperCase()
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    pill: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 10,
      flexShrink: 1,
      alignSelf: 'flex-start',
      marginLeft: -6,
      paddingLeft: 6,
      paddingRight: 10,
      paddingVertical: 4,
      borderRadius: 12,
    },
    titles: { flexShrink: 1, minWidth: 0 },
    label: { color: c.muted, fontSize: 11, lineHeight: 14 },
    name: { color: c.fg, fontSize: 16, lineHeight: 20, fontWeight: '700' },
    avatar: {
      width: 34,
      height: 34,
      borderRadius: 10,
      alignItems: 'center',
      justifyContent: 'center',
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel2,
    },
    pressed: { opacity: 0.7 },
    initial: { color: c.fg, fontSize: 14, fontWeight: '700' },
    optionInitial: { fontSize: 12 },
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
    optionAvatar: { width: 28, height: 28, borderRadius: 8 },
    optionText: { flex: 1, color: c.fgSoft, fontSize: 15 },
    optionCurrent: { color: c.fg, fontWeight: '600' },
  })
