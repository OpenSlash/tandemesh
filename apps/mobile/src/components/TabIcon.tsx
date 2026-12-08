import { Bot, ListTodo, MessageSquare, Sparkles } from 'lucide-react-native'

export type TabIconName = 'tasks' | 'agents' | 'direct' | 'assistant'

// The icons the web rail uses for the same places (web/src/components/layout.tsx).
const ICONS = {
  tasks: ListTodo,
  agents: Bot,
  direct: MessageSquare,
  assistant: Sparkles,
}

// Colour comes from the tab bar so it follows the light and dark themes.
export function TabIcon({ name, color }: { name: TabIconName; color: string }) {
  const Icon = ICONS[name]
  return <Icon size={20} color={color} strokeWidth={1.8} />
}
