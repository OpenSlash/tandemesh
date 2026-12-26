import { useEffect, useState } from 'react'
import { ActivityIndicator, FlatList, RefreshControl, StyleSheet, Text, View } from 'react-native'
import { MetaText, Row } from '../components/ui/row'
import { useTheme } from '../lib/theme'
import { TandemeshClient } from '../lib/api'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { userFacingError } from '../lib/errors'
import { useBadges } from '../lib/useBadges'
import { cn } from '../lib/utils'

interface Notification {
  id: string
  type: string
  title: string
  body?: string
  readAt?: string
}

// The plane titles a notification with what it is about; what happened is
// its type, worded here in the reader's language.
const WORDED = new Set(['run.succeeded', 'automation.recovered', 'group.succeeded', 'terminal.error'])

export function NotificationsScreen() {
  const { host, token } = useSession()
  const { t } = useI18n()
  const { colors } = useTheme()

  const { workspace } = useWorkspace()
  const { refresh: refreshBadges } = useBadges()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [items, setItems] = useState<Notification[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)

  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        const result = await client.notifications(workspace.id)
        if (!cancelled) setItems(result.notifications)
      } catch (nextError) {
        if (!cancelled) setError(userFacingError(nextError, t))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void load()
    return () => {
      cancelled = true
    }
  }, [client, workspace.id, t])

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

  return (
    <View className="flex-1 bg-bg">
      {loading ? (
        <View className="flex-1 items-center justify-center p-6">
          <ActivityIndicator color={colors.muted} />
        </View>
      ) : error ? (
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
              dim={Boolean(item.readAt)}
              leading={<View className={cn('rounded-[3px] w-1.5 h-1.5', !item.readAt && 'bg-accent')} />}
              meta={item.body ? <MetaText>{item.body}</MetaText> : undefined}
              onPress={() => void markRead(item.id)}
            />
          )}
        />
      )}
    </View>
  )
}

const styles = StyleSheet.create({ list: { paddingBottom: 32 } })
