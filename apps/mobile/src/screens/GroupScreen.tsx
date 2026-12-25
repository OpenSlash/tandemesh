import { useCallback, useState } from 'react'
import { Text, View } from 'react-native'
import { ChevronRight } from 'lucide-react-native'
import { TandemeshClient, type Agent, type GroupMember } from '../lib/api'
import { useI18n, type TranslationKey } from '../lib/i18n'
import { useAgentName } from '../lib/useAgentName'
import { useRouter } from '../lib/RouterContext'
import { useSession } from '../lib/SessionContext'
import { useTheme } from '../lib/theme'
import { ListView, useList } from '../components/WorkLists'
import { MetaText, Row } from '../components/ui/row'
import { RuntimeIcon } from '../components/HostIcons'

const ROLE_LABELS: Record<string, TranslationKey> = {
  lead: 'groups.role.lead',
  implementer: 'groups.role.implementer',
  reviewer: 'groups.role.reviewer',
}

type Member = GroupMember & { agent?: Agent }

/** One group: its members and their roles; each member opens its sessions. */
export function GroupScreen() {
  const { t } = useI18n()
  const { params, navigate } = useRouter()
  const agentName = useAgentName()
  const { host, token } = useSession()
  const { colors } = useTheme()
  const [client] = useState(() => new TandemeshClient(host, token))
  const [description, setDescription] = useState('')
  const id = params?.id ?? ''

  const load = useCallback(async () => {
    const detail = await client.group(id)
    const agents = await client.agents(detail.group.workspaceId)
    setDescription(detail.group.description)
    return (detail.members ?? []).map((member): Member => ({ ...member, agent: agents.items.find((agent) => agent.id === member.agentId) }))
  }, [client, id])
  const state = useList<Member>(load)

  return (
    <View className="flex-1 bg-bg">
      <View className="px-5 py-3 border-b-hairline border-b-line gap-1">
        <Text className="text-fg text-lg font-semibold" numberOfLines={1}>{params?.name ?? id}</Text>
        {description ? <Text className="text-muted text-sm leading-[17px]">{description}</Text> : null}
      </View>
      <ListView
        state={state}
        empty={t('groups.noMembers')}
        keyOf={(member) => member.agentId}
        render={(member) => (
          <Row
            title={member.agent?.name ?? agentName(member.agentId)}
            leading={<RuntimeIcon name={member.agent?.backend ?? ''} size={16} />}
            onPress={() => navigate('AgentSessions', { id: member.agentId, name: member.agent?.name ?? agentName(member.agentId) })}
            meta={<MetaText>{[ROLE_LABELS[member.role] ? t(ROLE_LABELS[member.role]) : member.role, member.agent?.backend].filter(Boolean).join(' · ')}</MetaText>}
            trailing={<ChevronRight color={colors.faint} size={15} />}
          />
        )}
      />
    </View>
  )
}
