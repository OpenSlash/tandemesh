import { useState } from 'react'
import { Pressable, ScrollView, Text, View } from 'react-native'
import { Bot } from 'lucide-react-native'
import { TandemeshClient, type Agent, type Task } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { useTheme } from '../lib/theme'
import { Checkbox } from './ui/checkbox'
import { ChatComposer } from './chat/ChatComposer'
import { isLocalTask, useSourceName } from './TaskSource'
import { cn } from '../lib/utils'

/** The @-word being typed at the end of the text, if any. */
function typedMention(text: string): { start: number; query: string } | null {
  const match = /(^|\s)@([^\s@]*)$/.exec(text)
  return match ? { start: text.length - match[2].length - 1, query: match[2].toLowerCase() } : null
}

/** The first agent the text mentions, longest names first so "@Dev 2" wins over "@Dev". */
function mentionedAgent(text: string, agents: Agent[]): Agent | undefined {
  return agents
    .filter((agent) => text.includes(`@${agent.name}`))
    .sort((a, b) => b.name.length - a.name.length || text.indexOf(`@${a.name}`) - text.indexOf(`@${b.name}`))[0]
}

/**
 * The comment box of a task, as the web's TaskCommentBox. A comment stays in
 * Tandemesh; mentioning an agent hands it to that agent, and an external task
 * can also post it on its platform.
 */
export function TaskCommentBox({ task, agents, onSent }: { task: Task; agents: Agent[]; onSent: () => void }) {
  const { t } = useI18n()
  const { colors } = useTheme()
  const { host, token } = useSession()
  const [client] = useState(() => new TandemeshClient(host, token))
  const sourceName = useSourceName()
  const [body, setBody] = useState('')
  const [toPlatform, setToPlatform] = useState(false)
  const [sending, setSending] = useState(false)
  const [error, setError] = useState('')
  // Tandemesh's own agents (the assistant) do not take tasks.
  const workers = agents.filter((agent) => !agent.role)
  const local = isLocalTask(task)
  const target = mentionedAgent(body, workers)
  const busy = Boolean(target) && (task.activeRuns ?? 0) > 0
  const typing = typedMention(body)
  const suggestions = typing ? workers.filter((agent) => agent.name.toLowerCase().includes(typing.query)).slice(0, 8) : []

  const pick = (agent: Agent) => {
    if (!typing) return
    setBody(`${body.slice(0, typing.start)}@${agent.name} `)
  }

  const send = async () => {
    const text = body.trim()
    if (!text || busy) return
    setSending(true)
    setError('')
    try {
      const platform = !local && toPlatform
      if (target) await client.commentAndStart(task.id, text, platform, target.id)
      else if (platform) await client.addPlatformComment(task.id, text)
      else await client.addComment(task.id, text)
      setBody('')
      onSent()
    } catch (nextError) {
      setError(userFacingError(nextError, t))
    } finally {
      setSending(false)
    }
  }

  return (
    <View>
      <ChatComposer
        value={body}
        onChange={setBody}
        onSend={() => void send()}
        placeholder={t('task.commentPlaceholder')}
        canSend={!busy}
        sending={sending}
        above={
          suggestions.length > 0 ? (
            <ScrollView horizontal keyboardShouldPersistTaps="handled" contentContainerClassName="px-3 gap-1.5 pt-2" showsHorizontalScrollIndicator={false}>
              {suggestions.map((agent) => (
                <Pressable key={agent.id} className="flex-row items-center rounded-[14px] border border-line2 px-2.5 py-1.5 gap-[5px] bg-panel" onPress={() => pick(agent)}>
                  <Bot size={13} color={colors.muted} />
                  <Text className="text-fg text-sm">{agent.name}</Text>
                </Pressable>
              ))}
            </ScrollView>
          ) : null
        }
        toolbar={
          <View className="flex-row items-center flex-wrap shrink gap-1.5">
            {target ? (
              <View className={cn(
                  'flex-row items-center rounded-[13px] border px-[9px] gap-1 h-[26px] max-w-[180px]',
                  busy ? 'border-line2' : 'border-accent2/60 bg-accent/10',
                )}>
                <Bot size={13} color={busy ? colors.muted : colors.accent2} />
                <Text className={cn('shrink text-xs', busy ? 'text-muted' : 'text-accent2')} numberOfLines={1}>
                  {t('task.handTo', { agent: target.name })}
                </Text>
              </View>
            ) : null}
            {!local ? (
              <Checkbox small checked={toPlatform} onChange={setToPlatform} label={`${t('task.alsoPostTo')} ${sourceName(task.provider)}`} className="shrink" />
            ) : null}
          </View>
        }
      />
      {busy ? <Text className="mx-4 -mt-1 mb-2 text-muted text-xs">{t('task.commentAgentBusy')}</Text> : null}
      {error ? <Text className="mx-4 -mt-1 mb-2 text-xs text-err">{error}</Text> : null}
    </View>
  )
}
