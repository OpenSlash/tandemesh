import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, FlatList, Pressable, RefreshControl, StyleSheet, Text, View } from 'react-native'
import { useTheme, type ThemeColors } from '../lib/theme'
import { TandemeshClient } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { userFacingError } from '../lib/errors'
import { useBadges } from '../lib/useBadges'

interface Notification {
  id: string
  title: string
  body?: string
  readAt?: string
}

export function NotificationsScreen() {
  const { host, token } = useSession()
  const { t } = useI18n()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])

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
    <View style={styles.screen}>
      {loading ? (
        <View style={styles.center}>
          <ActivityIndicator color={colors.muted} />
        </View>
      ) : error ? (
        <View style={styles.center}>
          <Text style={styles.error}>{error}</Text>
        </View>
      ) : (
        <FlatList
          data={items}
          keyExtractor={(item) => item.id}
          contentContainerStyle={styles.list}
          refreshControl={<RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.muted} />}
          ListEmptyComponent={
            <View style={styles.center}>
              <Text style={styles.empty}>{t('notifications.empty')}</Text>
            </View>
          }
          renderItem={({ item }) => (
            <Pressable
              style={[styles.card, item.readAt ? styles.read : null]}
              onPress={() => void markRead(item.id)}
            >
              <Text style={styles.cardTitle}>{item.title}</Text>
              {item.body ? <Text style={styles.cardBody}>{item.body}</Text> : null}
              {error ? <Text style={styles.error}>{error}</Text> : null}
            </Pressable>
          )}
        />
      )}
    </View>
  )
}

const makeStyles = (c: ThemeColors) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: c.bg },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24 },
  error: { color: c.err, fontSize: 12, marginTop: 6 },
  empty: { color: c.muted, fontSize: 13 },
  list: { padding: 16, gap: 8, paddingBottom: 32 },
  card: { borderRadius: 8, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, padding: 14 },
  read: { opacity: 0.55 },
  cardTitle: { color: c.fg, fontSize: 14 },
  cardBody: { color: c.muted, fontSize: 12, marginTop: 5 },
})
