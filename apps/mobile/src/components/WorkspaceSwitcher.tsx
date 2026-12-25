import { useMemo, useState } from 'react'
import { Pressable, StyleSheet, Text, View } from 'react-native'
import { ChevronDown } from 'lucide-react-native'
import { useI18n } from '../lib/i18n'
import { useWorkspace } from '../lib/WorkspaceContext'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
import { Dialog } from './ui/dialog'
import { Option } from './ui/option'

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
      {open ? (
        <Dialog title={t('settings.workspace')} placement="top" flush onClose={() => setOpen(false)}>
          {workspaces.map((item) => (
            <Option
              key={item.id}
              label={item.name}
              selected={item.id === workspace.id}
              leading={
                <View style={[styles.avatar, styles.optionAvatar]}>
                  <Text style={[styles.initial, styles.optionInitial]}>{initial(item.name)}</Text>
                </View>
              }
              onPress={() => {
                selectWorkspace(item.id)
                setOpen(false)
              }}
            />
          ))}
        </Dialog>
      ) : null}
    </>
  )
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
    label: { color: c.muted, fontSize: font.xs, lineHeight: 14 },
    name: { color: c.fg, fontSize: font.lg, lineHeight: 20, fontWeight: '700' },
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
    initial: { color: c.fg, fontSize: font.base, fontWeight: '700' },
    optionInitial: { fontSize: font.sm },
    optionAvatar: { width: 28, height: 28, borderRadius: 8 },
  })
