import type { ReactNode } from 'react'
import { Pressable, StyleSheet, View } from 'react-native'
import { Settings2 } from 'lucide-react-native'
import { useI18n } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useTheme } from '../lib/theme'
import { NotificationBell } from './NotificationBell'
import { WorkspaceBar } from './WorkspaceSwitcher'

/**
 * The top of every tab: the workspace row on the tabs that follow it, then the tab's own
 * switcher, its actions, the bell and settings.
 */
export function TopBar({ children, actions, workspace = false }: { children?: ReactNode; actions?: ReactNode; workspace?: boolean }) {
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  return (
    <>
    {workspace ? <WorkspaceBar /> : null}
    <View style={[styles.bar, { borderBottomColor: colors.line }]}>
      <View style={styles.main}>{children}</View>
      {actions}
      <NotificationBell />
      <IconButton label={t('settings.title')} onPress={() => router.navigate('Settings')}>
        <Settings2 size={20} color={colors.fgSoft} strokeWidth={1.8} />
      </IconButton>
    </View>
    </>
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
  bar: {
    flexDirection: 'row',
    alignItems: 'center',
    height: 48,
    paddingLeft: 16,
    paddingRight: 6,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  main: { flex: 1, alignSelf: 'stretch', minWidth: 0, marginRight: 4 },
  icon: { width: 36, height: 36, alignItems: 'center', justifyContent: 'center' },
})
