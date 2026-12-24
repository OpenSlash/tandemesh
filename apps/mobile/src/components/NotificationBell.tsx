import { Bell } from 'lucide-react-native'
import { Pressable, Text, View } from 'react-native'
import { useI18n } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useBadges } from '../lib/useBadges'
import { useTheme } from '../lib/theme'

/** The header bell: unread count, and the way into the notification centre. */
export function NotificationBell() {
  const { t } = useI18n()
  const router = useRouter()
  const { unread } = useBadges()
  const { colors } = useTheme()
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={t('notifications.title')}
      hitSlop={8}
      className="items-center justify-center w-9 h-9"
      onPress={() => router.navigate('Notifications')}
    >
      <Bell size={20} color={colors.fgSoft} strokeWidth={1.8} />
      {unread > 0 ? (
        <View className="absolute top-0.5 right-0 items-center justify-center rounded-lg px-[3px] min-w-[15px] h-[15px] bg-fg">
          <Text className="text-[8.5px] font-bold text-bg">{unread > 99 ? '99+' : unread}</Text>
        </View>
      ) : null}
    </Pressable>
  )
}
