import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, StyleSheet, Text, View } from 'react-native'
import { Badge } from '../components/Badge'
import { Dialog } from '../components/Dialog'
import { Option } from '../components/Option'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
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
  const styles = useMemo(() => makeStyles(colors), [colors])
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
      <View style={styles.center}>
        {error ? (
          <Text style={styles.error}>{error}</Text>
        ) : (
          <>
            <ActivityIndicator color={colors.muted} />
            <Text style={styles.loading}>{t('live.loadingConversation')}</Text>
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
                <Badge
                  variant={item.status === 'active' ? 'ok' : 'secondary'}
                  label={item.status === 'disconnected' ? t('live.statusRecoverable') : item.status === 'active' ? t('live.statusOnline') : item.status}
                />
              }
              onPress={() => void select(item)}
            />
          ))}
          {conversations.length === 0 ? <Text style={styles.none}>{t('live.none')}</Text> : null}
        </Dialog>
      ) : null}
    </LiveSessionPanel>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg, padding: 24 },
    error: { color: c.err, fontSize: font.sm, textAlign: 'center' },
    loading: { color: c.muted, fontSize: font.sm, marginTop: 10 },
    none: { color: c.muted, fontSize: font.sm, paddingHorizontal: 16 },
  })
