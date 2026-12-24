import type { ReactNode } from 'react'
import { Text, View } from 'react-native'
import { Settings2 } from 'lucide-react-native'
import { useI18n } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useTheme } from '../lib/theme'
import { Button } from './ui/button'
import { NotificationBell } from './NotificationBell'
import { WorkspacePicker } from './WorkspaceSwitcher'

/**
 * The top of every tab, one container for all of them so the bell and settings never move:
 * a first row of the same height everywhere (the workspace switcher on the tabs that follow a
 * workspace, a title, or the tab's own content), then the tab's actions, the bell and
 * settings. With a workspace or a title the tab's own switcher takes a second row inside
 * the same container.
 */
export function TopBar({
  children,
  actions,
  workspace = false,
  title,
}: {
  children?: ReactNode
  actions?: ReactNode
  workspace?: boolean
  title?: string
}) {
  const { t } = useI18n()
  const router = useRouter()
  const { colors } = useTheme()
  return (
    <View className="border-b-hairline border-b-line">
      <View className="flex-row items-center h-14 pl-4 pr-1.5">
        <View className="flex-1 self-stretch justify-center min-w-0 mr-1">
          {workspace ? (
            <WorkspacePicker />
          ) : title ? (
            <Text className="text-lg font-bold text-fg" numberOfLines={1}>{title}</Text>
          ) : (
            children
          )}
        </View>
        {actions}
        <NotificationBell />
        <Button variant="ghost" size="icon" accessibilityLabel={t('settings.title')} onPress={() => router.navigate('Settings')}>
          <Settings2 size={20} color={colors.fgSoft} strokeWidth={1.8} />
        </Button>
      </View>
      {workspace || title ? <View className="flex-row px-4 h-10">{children}</View> : null}
    </View>
  )
}
