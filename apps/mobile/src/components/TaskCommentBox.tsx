import { useMemo, useState } from 'react'
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native'
import { Bot, Check } from 'lucide-react-native'
import { TandemeshClient, type Agent, type Task } from '../lib/api'
import { userFacingError } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { useSession } from '../lib/SessionContext'
import { tint, useTheme, type ThemeColors } from '../lib/theme'
import { ChatComposer } from './chat/ChatComposer'
import { isLocalTask, useSourceName } from './TaskSource'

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
  const styles = useMemo(() => makeStyles(colors), [colors])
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
            <ScrollView horizontal keyboardShouldPersistTaps="handled" contentContainerStyle={styles.suggestions} showsHorizontalScrollIndicator={false}>
              {suggestions.map((agent) => (
                <Pressable key={agent.id} style={styles.suggestion} onPress={() => pick(agent)}>
                  <Bot size={13} color={colors.muted} />
                  <Text style={styles.suggestionText}>{agent.name}</Text>
                </Pressable>
              ))}
            </ScrollView>
          ) : null
        }
        toolbar={
          <View style={styles.tools}>
            {target ? (
              <View style={[styles.handTo, busy ? styles.handToBusy : { borderColor: tint(colors.accent2, 0.6), backgroundColor: tint(colors.accent, 0.1) }]}>
                <Bot size={13} color={busy ? colors.muted : colors.accent2} />
                <Text style={[styles.handToText, { color: busy ? colors.muted : colors.accent2 }]} numberOfLines={1}>
                  {t('task.handTo', { agent: target.name })}
                </Text>
              </View>
            ) : null}
            {!local ? (
              <Pressable
                style={styles.platform}
                onPress={() => setToPlatform(!toPlatform)}
                accessibilityRole="checkbox"
                accessibilityState={{ checked: toPlatform }}
              >
                <View style={[styles.box, toPlatform && { backgroundColor: colors.accent2, borderColor: colors.accent2 }]}>
                  {toPlatform ? <Check size={10} color={colors.bg} strokeWidth={3} /> : null}
                </View>
                <Text style={styles.platformText} numberOfLines={1}>{`${t('task.alsoPostTo')} ${sourceName(task.provider)}`}</Text>
              </Pressable>
            ) : null}
          </View>
        }
      />
      {busy ? <Text style={styles.note}>{t('task.commentAgentBusy')}</Text> : null}
      {error ? <Text style={[styles.note, { color: colors.err }]}>{error}</Text> : null}
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    suggestions: { gap: 6, paddingHorizontal: 12, paddingTop: 8 },
    suggestion: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 5,
      borderRadius: 14,
      borderWidth: 1,
      borderColor: c.line2,
      backgroundColor: c.panel,
      paddingHorizontal: 10,
      paddingVertical: 6,
    },
    suggestionText: { color: c.fg, fontSize: 12 },
    tools: { flexDirection: 'row', alignItems: 'center', flexWrap: 'wrap', gap: 6, flexShrink: 1 },
    handTo: { flexDirection: 'row', alignItems: 'center', gap: 4, height: 26, borderRadius: 13, borderWidth: 1, paddingHorizontal: 9, maxWidth: 180 },
    handToBusy: { borderColor: c.line2 },
    handToText: { fontSize: 11, flexShrink: 1 },
    platform: { flexDirection: 'row', alignItems: 'center', gap: 6, height: 26, flexShrink: 1 },
    box: { width: 14, height: 14, borderRadius: 3, borderWidth: 1, borderColor: c.line2, alignItems: 'center', justifyContent: 'center' },
    platformText: { color: c.muted, fontSize: 11, flexShrink: 1 },
    note: { color: c.muted, fontSize: 11.5, marginHorizontal: 16, marginTop: -4, marginBottom: 8 },
  })
