import { useState } from 'react'
import { Alert, View } from 'react-native'
import { TandemeshClient } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useRouter } from '../lib/RouterContext'
import { useSession } from '../lib/SessionContext'
import { useWorkspace } from '../lib/WorkspaceContext'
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
    <View className="flex-1 bg-bg">
      <View className="flex-row items-center px-5 py-3 gap-3 border-b-hairline border-b-line">
        <Text className="flex-1 text-fg text-lg font-semibold" numberOfLines={1}>{name}</Text>
        <Button online size="sm" variant="primary" loading={creating} onPress={() => void start()}><Text>{t('agents.newSession')}</Text></Button>
      </View>
      <AgentSessionList agentId={id} />
    </View>
  )
}
