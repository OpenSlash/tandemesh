import type { TFunction } from './i18n'

/**
 * agentLabel names an agent for display. An agent id that is no longer in
 * the loaded list was deleted, so it reads as that instead of a raw id;
 * runtime names such as "claude" pass through. While the list is loading
 * the id is shown as is.
 */
export function agentLabel(agents: { id: string; name: string }[] | undefined, id: string | undefined, t: TFunction): string {
  if (!id) return ''
  const agent = agents?.find((a) => a.id === id)
  if (agent) return agent.name || id
  if (agents && id.startsWith('agt_')) return t('agents.deleted')
  return id
}
