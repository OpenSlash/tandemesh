import { useMemo, useState } from 'react'
import { Alert, StyleSheet, View } from 'react-native'
import { TandemeshClient } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
import { font } from '../lib/font'
import { useTheme, type ThemeColors } from '../lib/theme'
import { userFacingError } from '../lib/errors'
import { Button } from '../components/ui/button'
import { Text } from '../components/ui/text'
import { AgentSessionList } from '../components/WorkLists'

/** One agent's sessions, opened from the Agents list, as the web's agent page shows them. */
export function AgentSessionsScreen() {
  const { t } = useI18n()
  const { params, navigate } = useRouter()
  const { host, token } = useSession()
  const { workspace } = useWorkspace()
  const { colors } = useTheme()
  const styles = useMemo(() => makeStyles(colors), [colors])
  const [client] = useState(() => new TandemeshClient(host, token))
  const [creating, setCreating] = useState(false)
  const id = params?.id ?? ''
  const name = params?.name ?? id

  const start = async () => {
    setCreating(true)
    try {
      const session = await client.createSession(workspace.id, name, id)
      navigate('SessionDetail', { id: session.id })
    } catch (error) {
      Alert.alert(t('live.startFailed'), userFacingError(error, t))
    } finally {
      setCreating(false)
    }
  }

  return (
    <View style={styles.screen}>
      <View style={styles.header}>
        <Text style={styles.title} numberOfLines={1}>{name}</Text>
        <Button size="sm" variant="primary" loading={creating} onPress={() => void start()}><Text>{t('agents.newSession')}</Text></Button>
      </View>
      <AgentSessionList agentId={id} />
    </View>
  )
}

const makeStyles = (c: ThemeColors) =>
  StyleSheet.create({
    screen: { flex: 1, backgroundColor: c.bg },
    header: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 12,
      paddingHorizontal: 20,
      paddingVertical: 12,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: c.line,
    },
    title: { flex: 1, color: c.fg, fontSize: font.lg, fontWeight: '600' },
  })
