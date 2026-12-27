import { useEffect, useState } from 'react'
import { ActivityIndicator, FlatList, RefreshControl, StyleSheet, Text, View } from 'react-native'
import { MetaText, Row } from '../components/ui/row'
import { useTheme } from '../lib/theme'
import { TandemeshClient } from '../lib/api'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { useConnectivity, useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { useRouter } from '../lib/RouterContext'
import { notificationTarget } from '../lib/notificationTarget'
import { userFacingError } from '../lib/errors'
import { useBadges } from '../lib/useBadges'

interface Notification {
  id: string
  type: string
  title: string
  body?: string
  link?: string
  readAt?: string
}

// The plane titles a notification with what it is about; what happened is
// its type, worded here in the reader's language.
const WORDED = new Set(['run.succeeded', 'automation.recovered', 'group.succeeded', 'terminal.error'])

export function NotificationsScreen() {
  const { host, token } = useSession()
  const { t } = useI18n()
  const { colors } = useTheme()
  const router = useRouter()

  const { workspace } = useWorkspace()
  const { refresh: refreshBadges } = useBadges()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [items, setItems] = useState<Notification[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const { reconnects } = useConnectivity()
  const [refreshing, setRefreshing] = useState(false)

  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        const result = await client.notifications(workspace.id)
        if (cancelled) return
        setItems(result.notifications)
        setError('')
      } catch (nextError) {
        if (!cancelled) setError(userFacingError(nextError, t))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    client.saved
      .notifications(workspace.id)
      .then((kept) => {
        if (cancelled) return
        setItems(kept.notifications)
        setLoading(false)
      })
      .catch(() => {
        // Nothing kept: the plane's answer comes first.
      })
    void load()
    return () => {
      cancelled = true
    }
  }, [client, workspace.id, t, reconnects])

  const refresh = async () => {
    setRefreshing(true)
    try {
      const result = await client.notifications(workspace.id)
      setItems(result.notifications)
      setError('')
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setRefreshing(false)
    }
  }

  const markRead = async (id: string) => {
    try {
      await client.markNotificationRead(id)
      refreshBadges()
      setItems((current) =>
        current.map((item) =>
          item.id === id ? { ...item, readAt: item.readAt ?? new Date().toISOString() } : item,
        ),
      )
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    }
  }

  const open = (item: Notification) => {
    if (!item.readAt) void markRead(item.id)
    const target = notificationTarget(item.link)
    if (target) router.navigate(target.name, { id: target.id, ...(target.name === 'Terminal' && { workspaceId: workspace.id }) })
  }

  return (
    <View className="flex-1 bg-bg">
      {loading ? (
        <View className="flex-1 items-center justify-center p-6">
          <ActivityIndicator color={colors.muted} />
        </View>
      ) : error && items.length === 0 ? (
        <View className="flex-1 items-center justify-center p-6">
          <Text className="mt-1.5 text-err text-sm">{error}</Text>
        </View>
      ) : (
        <FlatList
          data={items}
          keyExtractor={(item) => item.id}
          contentContainerStyle={styles.list}
          refreshControl={<RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.muted} />}
          ListEmptyComponent={
            <View className="flex-1 items-center justify-center p-6">
              <Text className="text-muted text-base">{t('notifications.empty')}</Text>
            </View>
          }
          renderItem={({ item }) => (
            <Row
              title={WORDED.has(item.type) ? t(`notice.${item.type}` as TranslationKey, { subject: item.title }) : item.title}
              unread={!item.readAt}
              meta={item.body ? <MetaText>{item.body}</MetaText> : undefined}
              onPress={() => open(item)}
            />
          )}
        />
      )}
    </View>
  )
}

const styles = StyleSheet.create({ list: { paddingBottom: 32 } })
