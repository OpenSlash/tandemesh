import { useCallback, useEffect, useMemo, useState } from 'react'
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native'
import { Modal } from '../components/Modal'
import { Check, History, SquarePen } from 'lucide-react-native'
import { ASSISTANT_ROLE, ASSISTANT_WORKSPACE, TandemeshClient, type Agent, type AgentSession } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useTheme, type ThemeColors } from '../lib/theme'
import { Screen, useTopInset } from '../components/Screen'
import { IconButton, TopBar } from '../components/TopBar'
import { shortTime } from '../components/WorkLists'
import { useTabBarClearance } from '../components/AppTabBar'
import { SessionChat } from './SessionDetailScreen'

/**
 * The global assistant: it opens on the chat under way, with its history one
 * button away. Its chats span every workspace and are kept apart from direct
 * conversations and other agents' sessions. It is set up on the desktop or web.
 */
export function AssistantScreen() {
  const { t } = useI18n()
  const { host, token } = useSession()
  const { colors } = useTheme()
  const top = useTopInset()
  const clearance = useTabBarClearance()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(host, token))
  const [assistant, setAssistant] = useState<Agent | null | undefined>(undefined)
  const [history, setHistory] = useState<AgentSession[]>([])
  // '' is a new chat, until its first message creates the session.
  const [sessionId, setSessionId] = useState<string | null>(null)
  // Bumped when the user picks a chat, not when a new one gets its id, so the
  // chat under way keeps its state.
  const [chatKey, setChatKey] = useState(0)
  const [historyOpen, setHistoryOpen] = useState(false)

  const loadHistory = useCallback(async () => {
    const result = await client.sessions(ASSISTANT_WORKSPACE, { role: ASSISTANT_ROLE })
    const items = [...(result.sessions ?? [])].sort((a, b) => (b.updatedAt ?? '').localeCompare(a.updatedAt ?? ''))
    setHistory(items)
    return items
  }, [client])

  useEffect(() => {
    void (async () => {
      try {
        const agents = await client.agents('all', ASSISTANT_ROLE)
        const found = agents.items.find((agent) => agent.role === ASSISTANT_ROLE) ?? null
        setAssistant(found)
        if (!found) return
        const items = await loadHistory()
        setSessionId((current) => current ?? items.find((item) => item.status !== 'closed')?.id ?? '')
      } catch {
        setAssistant(null)
      }
    })()
  }, [client, loadHistory])

  const pick = (id: string) => {
    setSessionId(id)
    setChatKey((key) => key + 1)
    setHistoryOpen(false)
  }

  const create = async () => {
    // Untitled: the plane names it after the first message.
    const session = await client.createSession(ASSISTANT_WORKSPACE, '', assistant!.id)
    setSessionId(session.id)
    void loadHistory()
    return session.id
  }

  return (
    <Screen>
      <TopBar
        actions={
          assistant ? (
            <>
              <IconButton
                label={t('assistant.history')}
                onPress={() => {
                  setHistoryOpen(true)
                  void loadHistory()
                }}
              >
                <History size={20} color={colors.fgSoft} strokeWidth={1.8} />
              </IconButton>
              <IconButton label={t('assistant.newChat')} onPress={() => pick('')}>
                <SquarePen size={19} color={colors.fgSoft} strokeWidth={1.8} />
              </IconButton>
            </>
          ) : null
        }
      >
        <View style={styles.titleWrap}>
          <Text style={styles.title} numberOfLines={1}>
            {history.find((item) => item.id === sessionId)?.title || t('assistant.title')}
          </Text>
        </View>
      </TopBar>
      {assistant === undefined || (assistant && sessionId === null) ? (
        <View style={styles.center}>
          <ActivityIndicator color={colors.muted} />
        </View>
      ) : assistant === null ? (
        <View style={styles.center}>
          <Text style={styles.empty}>{t('assistant.notSetUp')}</Text>
        </View>
      ) : (
        <SessionChat key={chatKey} sessionId={sessionId ?? ''} create={create} bare bottomGap={clearance} />
      )}

      <Modal visible={historyOpen} transparent animationType="fade" onRequestClose={() => setHistoryOpen(false)}>
        <Pressable
          accessible={false}
          style={styles.backdrop}
          onPress={() => setHistoryOpen(false)}
          onAccessibilityEscape={() => setHistoryOpen(false)}
        >
          <View style={[styles.sheet, { marginTop: top + 52 }]}>
            <Text style={styles.heading}>{t('assistant.history')}</Text>
            <ScrollView style={styles.historyList}>
              {history.length === 0 ? <Text style={styles.none}>{t('assistant.empty')}</Text> : null}
              {history.map((item) => (
                <Pressable key={item.id} style={({ pressed }) => [styles.option, pressed && styles.pressed]} onPress={() => pick(item.id)}>
                  <View style={styles.optionBody}>
                    <Text style={[styles.optionText, item.id === sessionId && styles.optionCurrent]} numberOfLines={1}>
                      {item.title || t('assistant.newChat')}
                    </Text>
                    <Text style={styles.optionMeta}>{shortTime(item.updatedAt)}</Text>
                  </View>
                  {item.id === sessionId ? <Check size={16} color={colors.fg} /> : null}
                </Pressable>
              ))}
            </ScrollView>
          </View>
        </Pressable>
      </Modal>
    </Screen>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    titleWrap: { flex: 1, justifyContent: 'center' },
    title: { color: c.fg, fontSize: 17, fontWeight: '700' },
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24 },
    empty: { color: c.muted, fontSize: 13, lineHeight: 19, textAlign: 'center' },
    backdrop: { flex: 1, backgroundColor: 'rgba(0,0,0,0.45)', paddingHorizontal: 10 },
    sheet: { borderRadius: 12, borderWidth: 1, borderColor: c.line, backgroundColor: c.panel, paddingVertical: 6 },
    heading: { color: c.muted, fontSize: 11, fontWeight: '600', letterSpacing: 0.6, textTransform: 'uppercase', paddingHorizontal: 14, paddingVertical: 8 },
    historyList: { maxHeight: 460 },
    none: { color: c.muted, fontSize: 13, paddingHorizontal: 14, paddingVertical: 10 },
    option: { flexDirection: 'row', alignItems: 'center', gap: 10, paddingHorizontal: 14, paddingVertical: 10 },
    optionBody: { flex: 1, minWidth: 0 },
    optionText: { color: c.fgSoft, fontSize: 14 },
    optionCurrent: { color: c.fg, fontWeight: '600' },
    optionMeta: { color: c.faint, fontSize: 11, marginTop: 2 },
    pressed: { opacity: 0.7 },
  })
