import { NavLink } from 'react-router-dom'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'

/**
 * Switches between a workspace's agents, its groups, its flows and the
 * instructions they all read; for all workspaces, between their agents,
 * groups and flows.
 */
export function AgentTabs({ all = false }: { all?: boolean }) {
  const { t } = useI18n()
  const tabs = [
    { to: '/agents', label: t('page.agents'), end: true },
    { to: '/groups', label: t('page.groups'), end: false },
    { to: '/flows', label: t('page.flows'), end: false },
    ...(all ? [] : [{ to: '/agents/instructions', label: t('agentTabs.instructions'), end: true }]),
  ]
  return (
    <div className="mb-4 flex gap-1 border-b border-line">
      {tabs.map((tab) => (
        <NavLink
          key={tab.to}
          to={all ? `${tab.to}?scope=all` : tab.to}
          end={tab.end}
          className={({ isActive }) =>
            cn(
              '-mb-px border-b-2 px-3 py-1.5 text-[12.5px] transition-colors',
              isActive ? 'border-fg text-fg' : 'border-transparent text-muted hover:text-fg',
            )
          }
        >
          {tab.label}
        </NavLink>
      ))}
    </div>
  )
}
