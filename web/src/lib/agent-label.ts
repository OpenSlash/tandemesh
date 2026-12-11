import { useQuery } from '@tanstack/react-query'
import { api } from './api'
import { useI18n } from './i18n'

/**
 * Names agents for display, whatever workspace they serve; the assistant,
 * which agent lists leave out, included. An id that is in neither was
 * deleted, so it reads as that instead of a raw id. Runtime names such as
 * "claude" pass through.
 */
export function useAgentName(): (id?: string) => string {
  const { t } = useI18n()
  const agents = useQuery({ queryKey: ['agents', 'all'], queryFn: () => api.agents('all') })
  const assistant = useQuery({ queryKey: ['assistant'], queryFn: api.assistant })
  const loaded = agents.isSuccess && !assistant.isPending
  return (id) => {
    if (!id) return ''
    const agent = agents.data?.items.find((a) => a.id === id) ?? (assistant.data?.agent?.id === id ? assistant.data.agent : undefined)
    if (agent?.name) return agent.name
    if (!id.startsWith('agt_')) return id
    return loaded ? t('agents.deleted') : '…'
  }
}
