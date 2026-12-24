import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, Text, View } from 'react-native'
import { Badge } from '../components/ui/badge'
import { Dialog } from '../components/ui/dialog'
import { Option } from '../components/ui/option'
import { useTheme } from '../lib/theme'
import { TandemeshClient, type Conversation } from '../lib/api'
import { useSession } from '../lib/SessionContext'
import { useRouter } from '../lib/RouterContext'
import { useI18n } from '../lib/i18n'
import { LiveSessionPanel } from '../components/LiveSessionPanel'
import { userFacingError } from '../lib/errors'

export function ConversationScreen() {
  const { host, token } = useSession()
  const { params, back, navigate } = useRouter()
  const { t } = useI18n()
  const { colors } = useTheme()
  const conversationId = params?.id ?? ''
  const [conversation, setConversation] = useState<Conversation | null>(null)
  const [conversations, setConversations] = useState<Conversation[]>([])
  const [pickerOpen, setPickerOpen] = useState(false)
  const [error, setError] = useState('')
  const client = useMemo(() => new TandemeshClient(host, token), [host, token])

  useEffect(() => {
    if (!conversationId) return
    client
      .conversation(conversationId)
      .then((result) => {
        setConversation(result.conversation)
        return client.conversations(result.conversation.workspaceId)
      })
      .then((result) => setConversations(result.items))
      .catch((nextError) => setError(userFacingError(nextError, t)))
  }, [conversationId, client, t])

  const select = async (target: Conversation) => {
    setPickerOpen(false)
    if (target.status === 'disconnected' && target.backendSessionId) {
      try {
        await client.resumeConversation(target.id)
      } catch {
        // The conversation page shows a reconnect action.
      }
    }
    navigate('Conversation', { id: target.id })
  }

  if (!conversation) {
    return (
      <View className="flex-1 items-center justify-center p-6 bg-bg">
        {error ? (
          <Text className="text-err text-sm text-center">{error}</Text>
        ) : (
          <>
            <ActivityIndicator color={colors.muted} />
            <Text className="mt-2.5 text-muted text-sm">{t('live.loadingConversation')}</Text>
          </>
        )}
      </View>
    )
  }

  return (
    <LiveSessionPanel
      visible
      onClose={back}
      hostId={conversation.hostId}
      conversationId={conversation.id}
      conversation={conversation}
      onOpenSessions={() => setPickerOpen(true)}
    >
      {pickerOpen ? (
        <Dialog title={t('live.switchConversation')} placement="bottom" flush onClose={() => setPickerOpen(false)}>
          {conversations.map((item) => (
            <Option
              key={item.id}
              label={item.title}
              detail={[item.runtimeId, item.cwd].filter(Boolean).join(' · ')}
              selected={item.id === conversation.id}
              trailing={
                <Badge variant={item.status === 'active' ? 'ok' : 'secondary'}>
                  {item.status === 'disconnected' ? t('live.statusRecoverable') : item.status === 'active' ? t('live.statusOnline') : item.status}
                </Badge>
              }
              onPress={() => void select(item)}
            />
          ))}
          {conversations.length === 0 ? <Text className="px-4 text-muted text-sm">{t('live.none')}</Text> : null}
        </Dialog>
      ) : null}
    </LiveSessionPanel>
  )
}
