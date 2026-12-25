import { useCallback, useEffect, useState } from 'react'
import { ActivityIndicator, Text, View } from 'react-native'
import { History, SquarePen } from 'lucide-react-native'
import { Icon } from '../components/ui/icon'
import { ASSISTANT_ROLE, ASSISTANT_WORKSPACE, TandemeshClient, type Agent, type AgentSession } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useTheme } from '../lib/theme'
import { Screen } from '../components/Screen'
import { Button } from '../components/ui/button'
import { Dialog } from '../components/ui/dialog'
import { Option } from '../components/ui/option'
import { TopBar } from '../components/TopBar'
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
  const clearance = useTabBarClearance()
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

  const create = async (model?: string) => {
    // Untitled: the plane names it after the first message.
    const session = await client.createSession(ASSISTANT_WORKSPACE, '', assistant!.id, model)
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
              <Button variant="ghost" size="icon" accessibilityLabel={t('assistant.history')} onPress={() => {
                  setHistoryOpen(true)
                  void loadHistory()
                }}
              >
                <Icon as={History} size={20} strokeWidth={1.8} className="text-fg-soft" />
              </Button>
              <Button variant="ghost" size="icon" accessibilityLabel={t('assistant.newChat')} onPress={() => pick('')}>
                <Icon as={SquarePen} size={19} strokeWidth={1.8} className="text-fg-soft" />
              </Button>
            </>
          ) : null
        }
      >
        <View className="flex-1 justify-center">
          <Text className="text-fg text-lg font-bold" numberOfLines={1}>
            {history.find((item) => item.id === sessionId)?.title || t('assistant.title')}
          </Text>
        </View>
      </TopBar>
      {assistant === undefined || (assistant && sessionId === null) ? (
        <View className="flex-1 items-center justify-center p-6">
          <ActivityIndicator color={colors.muted} />
        </View>
      ) : assistant === null ? (
        <View className="flex-1 items-center justify-center p-6">
          <Text className="text-muted text-base leading-[19px] text-center">{t('assistant.notSetUp')}</Text>
        </View>
      ) : (
        <SessionChat key={chatKey} sessionId={sessionId ?? ''} create={create} agentId={assistant.id} bare bottomGap={clearance} />
      )}

      {historyOpen ? (
        <Dialog title={t('assistant.history')} placement="top" flush onClose={() => setHistoryOpen(false)}>
          {history.length === 0 ? <Text className="px-4 py-2.5 text-muted text-base">{t('assistant.empty')}</Text> : null}
          {history.map((item) => (
            <Option
              key={item.id}
              label={item.title || t('assistant.newChat')}
              detail={shortTime(item.updatedAt)}
              selected={item.id === sessionId}
              onPress={() => pick(item.id)}
            />
          ))}
        </Dialog>
      ) : null}
    </Screen>
  )
}
