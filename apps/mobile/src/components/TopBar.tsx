import type { ReactNode } from 'react'
import { Pressable, StyleSheet, View } from 'react-native'
import { Settings2 } from 'lucide-react-native'
import { useI18n } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useTheme } from '../lib/theme'
import { NotificationBell } from './NotificationBell'
import { WorkspacePicker } from './WorkspaceSwitcher'

/**
 * The top of every tab, one container for all of them so the bell and settings never move:
 * a first row of the same height everywhere (the workspace switcher on the tabs that follow a
 * workspace, or the tab's own content), then the tab's actions, the bell and settings. On
 * the workspace tabs the tab's own switcher takes a second row inside the same container.
 */
export function TopBar({ children, actions, workspace = false }: { children?: ReactNode; actions?: ReactNode; workspace?: boolean }) {
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  return (
    <View style={[styles.container, { borderBottomColor: colors.line }]}>
      <View style={styles.bar}>
        <View style={styles.main}>{workspace ? <WorkspacePicker /> : children}</View>
        {actions}
        <NotificationBell />
        <IconButton label={t('settings.title')} onPress={() => router.navigate('Settings')}>
          <Settings2 size={20} color={colors.fgSoft} strokeWidth={1.8} />
        </IconButton>
      </View>
      {workspace ? <View style={styles.sub}>{children}</View> : null}
    </View>
  )
}

/** A 36 pt square tap target for a header icon. */
export function IconButton({ label, onPress, children }: { label: string; onPress: () => void; children: ReactNode }) {
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} hitSlop={6} style={styles.icon} onPress={onPress}>
      {children}
    </Pressable>
  )
}

const styles = StyleSheet.create({
  container: { borderBottomWidth: StyleSheet.hairlineWidth },
  bar: { flexDirection: 'row', alignItems: 'center', height: 56, paddingLeft: 16, paddingRight: 6 },
  sub: { flexDirection: 'row', height: 40, paddingHorizontal: 16 },
  main: { flex: 1, alignSelf: 'stretch', justifyContent: 'center', minWidth: 0, marginRight: 4 },
  icon: { width: 36, height: 36, alignItems: 'center', justifyContent: 'center' },
})
