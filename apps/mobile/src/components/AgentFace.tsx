import { Bot, UsersRound } from 'lucide-react-native'
import { View } from 'react-native'
import { useAgentRuntime } from '../lib/useAgentName'
import { RuntimeIcon } from './HostIcons'
import { Icon } from './ui/icon'

const SQUARE = 'h-[22px] w-[22px] items-center justify-center rounded-[6px] border border-line2 bg-panel2'

/** An agent's face, as on the web: a square with its runtime's icon, or a robot when that is not known. */
export function AgentFace({ id }: { id?: string }) {
  return <View className={SQUARE}><AgentIcon id={id} /></View>
}

export function GroupFace() {
  return <View className={SQUARE}><Icon as={UsersRound} size={13} className="text-fg" /></View>
}

/** The icon alone, for a place as low as a line of text. */
export function AgentIcon({ id, size = 13 }: { id?: string; size?: number }) {
  const runtime = useAgentRuntime(id)
  if (!runtime) return <Icon as={Bot} size={size} className="text-fg" />
  return <RuntimeIcon registryId={runtime.registryId} name={runtime.name} size={size} />
}
