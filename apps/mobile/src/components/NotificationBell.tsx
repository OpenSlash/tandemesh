import { Bell } from 'lucide-react-native'
import { Pressable, StyleSheet, Text, View } from 'react-native'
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
      style={styles.button}
      onPress={() => router.navigate('Notifications')}
    >
      <Bell size={20} color={colors.fgSoft} strokeWidth={1.8} />
      {unread > 0 ? (
        <View style={[styles.badge, { backgroundColor: colors.fg }]}>
          <Text style={[styles.badgeText, { color: colors.bg }]}>{unread > 99 ? '99+' : unread}</Text>
        </View>
      ) : null}
    </Pressable>
  )
}

const styles = StyleSheet.create({
  button: { width: 36, height: 36, alignItems: 'center', justifyContent: 'center' },
  badge: {
    position: 'absolute',
    top: 2,
    right: 0,
    minWidth: 15,
    height: 15,
    borderRadius: 8,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 3,
  },
  badgeText: { fontSize: 8.5, fontWeight: '700' },
})
