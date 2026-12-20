import { useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native'
import { Modal } from '../components/Modal'
import { useTheme, type ThemeColors } from '../lib/theme'
import { TandemeshClient, type Conversation } from '../lib/api'
import { useSession } from '../lib/SessionContext'
import { useRouter } from '../lib/RouterContext'
import { useI18n } from '../lib/i18n'
import { LiveSessionPanel } from '../components/LiveSessionPanel'
import { userFacingError } from '../lib/errors'
import { DIALOG_WIDTH } from '../lib/layout'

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
      <Modal visible={pickerOpen} transparent animationType="slide" onRequestClose={() => setPickerOpen(false)}>
        <Pressable
          accessible={false}
          style={styles.backdrop}
          onPress={() => setPickerOpen(false)}
          onAccessibilityEscape={() => setPickerOpen(false)}
        >
          <View style={styles.sheet}>
            <Text style={styles.title}>{t('live.switchConversation')}</Text>
            <ScrollView style={styles.list}>
              {conversations.map((item) => (
                <Pressable
                  key={item.id}
                  style={[styles.row, item.id === conversation.id && styles.rowActive]}
                  onPress={() => void select(item)}
                >
                  <View style={styles.rowBody}>
                    <Text style={styles.rowTitle} numberOfLines={1}>{item.title}</Text>
                    <Text style={styles.rowMeta} numberOfLines={1}>
                      {item.runtimeId} · {item.cwd ?? ''}
                    </Text>
                  </View>
                  <Text style={[styles.rowStatus, item.status === 'active' && styles.rowStatusActive]}>
                    {item.status === 'disconnected' ? t('live.statusRecoverable') : item.status === 'active' ? t('live.statusOnline') : item.status}
                  </Text>
                </Pressable>
              ))}
              {conversations.length === 0 && <Text style={styles.rowMeta}>{t('live.none')}</Text>}
            </ScrollView>
          </View>
        </Pressable>
      </Modal>
    </LiveSessionPanel>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg, padding: 24 },
    error: { color: c.err, fontSize: 12, textAlign: 'center' },
    loading: { color: c.muted, fontSize: 12, marginTop: 10 },
    backdrop: { flex: 1, backgroundColor: 'rgba(0,0,0,0.55)', justifyContent: 'flex-end' },
    sheet: {
      ...DIALOG_WIDTH,
      maxHeight: '70%',
      backgroundColor: c.bg,
      borderTopLeftRadius: 18,
      borderTopRightRadius: 18,
      padding: 18,
      paddingBottom: 28,
    },
    title: { color: c.fg, fontSize: 17, fontWeight: '600', marginBottom: 10 },
    list: { maxHeight: 420 },
    row: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 10,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: c.line,
      paddingVertical: 11,
      paddingHorizontal: 4,
    },
    rowActive: { backgroundColor: c.panel2, borderRadius: 8 },
    rowBody: { flex: 1, minWidth: 0 },
    rowTitle: { color: c.fg, fontSize: 13.5 },
    rowMeta: { color: c.muted, fontSize: 10.5, marginTop: 3 },
    rowStatus: { color: c.muted, fontSize: 10 },
    rowStatusActive: { color: c.ok },
  })
