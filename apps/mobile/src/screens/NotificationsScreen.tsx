import { useCallback, useState } from 'react'
import { View } from 'react-native'
import { Button } from '../components/ui/button'
import { MetaText, Row } from '../components/ui/row'
import { Segmented } from '../components/ui/segmented'
import { Text } from '../components/ui/text'
import { ListView, shortTime, useList, useWorkspaceName } from '../components/WorkLists'
import { TandemeshClient, type Notification } from '../lib/api'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { notificationTarget } from '../lib/notificationTarget'
import { useRouter } from '../lib/RouterContext'
import { useSession } from '../lib/SessionContext'
import { useBadges } from '../lib/useBadges'

// The plane titles a notification with what it is about; what happened is
// its type, worded here in the reader's language.
const WORDED = new Set(['run.succeeded', 'run.handed_back', 'automation.recovered', 'group.succeeded', 'terminal.error'])

/** Work that is done, across workspaces, as on the web. What was read moves out of the way, to All. */
export function NotificationsScreen() {
  const { host, token } = useSession()
  const { t } = useI18n()
  const router = useRouter()
  const { refresh: refreshBadges } = useBadges()
  const workspaceName = useWorkspaceName()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [tab, setTab] = useState<'unread' | 'all'>('unread')
  const [marking, setMarking] = useState(false)
  const load = useCallback(async (from: TandemeshClient) => (await from.notifications(tab === 'unread')).notifications, [tab])
  const state = useList<Notification>(client, load)

  const open = (item: Notification) => {
    if (!item.readAt) {
      const readAt = new Date().toISOString()
      state.setItems((current) => current.map((other) => (other.id === item.id ? { ...other, readAt } : other)))
      // Read state is a nicety; opening the page must not wait on it.
      client.markNotificationRead(item.id).then(refreshBadges).catch(() => {})
    }
    const target = notificationTarget(item.link)
    if (target) router.navigate(target.name, { id: target.id, ...(target.name === 'Terminal' && { workspaceId: item.workspaceId }) })
  }

  const markAll = async () => {
    setMarking(true)
    try {
      await client.markAllNotificationsRead()
      refreshBadges()
    } catch {
      // The reload says what is wrong.
    }
    await state.reload()
    setMarking(false)
  }

  return (
    <View className="flex-1 bg-bg">
      <View className="flex-row items-center justify-between gap-3 px-4 py-2 border-b-hairline border-b-line">
        <Segmented
          value={tab}
          onChange={setTab}
          label={t('notifications.title')}
          options={[
            { value: 'unread', label: t('notifications.unread') },
            { value: 'all', label: t('common.all') },
          ]}
        />
        <Button online className="shrink" size="sm" loading={marking} disabled={!state.items.some((item) => !item.readAt)} onPress={() => void markAll()}>
          <Text numberOfLines={1} className="shrink">{t('notifications.markAllRead')}</Text>
        </Button>
      </View>
      <ListView
        state={state}
        empty={t(tab === 'unread' ? 'notifications.noUnread' : 'notifications.empty')}
        keyOf={(item) => item.id}
        render={(item) => (
          <Row
            title={WORDED.has(item.type) ? t(`notice.${item.type}` as TranslationKey, { subject: item.title }) : item.title}
            unread={!item.readAt}
            onPress={() => open(item)}
            meta={<MetaText>{[workspaceName(item.workspaceId), shortTime(item.createdAt), item.body].filter(Boolean).join(' · ')}</MetaText>}
          />
        )}
      />
    </View>
  )
}
