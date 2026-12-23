import { NavLink } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { api } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { useWorkspace } from '../lib/workspace'
import { CountBadge } from './count-badge'

interface PageTab {
  to: string
  label: string
  count?: number
  /** Something new, without saying how much. */
  dot?: boolean
  /** Another page shown under this tab. */
  also?: string
}

/** Pages that share one sidebar entry, switched above their titles. */
function PageTabs({ tabs }: { tabs: PageTab[] }) {
  return (
    <div className="mb-4 flex gap-1 border-b border-line">
      {tabs.map((tab) => (
        <NavLink
          key={tab.to}
          to={tab.to}
          end
          className={({ isActive }) =>
            cn(
              '-mb-px flex items-center gap-1.5 border-b-2 px-3 py-1.5 text-base transition-colors',
              isActive || window.location.pathname === tab.also ? 'border-fg text-fg' : 'border-transparent text-muted hover:text-fg',
            )
          }
        >
          {tab.label}
          <CountBadge count={tab.count} dot={tab.dot} />
        </NavLink>
      ))}
    </div>
  )
}

/** What waits in the inbox, across workspaces: decisions, your unread tasks, and news. */
export function useInbox() {
  // Counts what My tasks opens on: the tasks assigned to you.
  const { data: me } = useQuery({ queryKey: ['me'], queryFn: () => api.me() })
  const myName = me?.name || 'me'
  const { data: counts } = useQuery({
    queryKey: ['inbox-tasks', 'all', 'counts', myName],
    queryFn: () => api.inboxCounts('all', myName),
    refetchInterval: 30000,
  })
  const { data: attention } = useQuery({
    queryKey: ['attention', 'all', 'mine'],
    queryFn: () => api.attention('all', true),
    refetchIntervalInBackground: true,
    refetchInterval: 15000,
  })
  const { data: notifications } = useQuery({
    queryKey: ['notifications', 'all', 'unread'],
    queryFn: () => api.notifications('all', { unread: true, limit: 1 }),
    refetchInterval: 30000,
  })
  return {
    attention: attention?.items,
    needsYou: attention?.items.length ?? 0,
    unreadTasks: counts?.unread ?? 0,
    news: Boolean(notifications?.notifications.length),
  }
}

export function InboxTabs() {
  const { t } = useI18n()
  const { needsYou, unreadTasks, news } = useInbox()
  return (
    <PageTabs
      tabs={[
        { to: '/needs-you', label: t('nav.needsYou'), count: needsYou },
        { to: '/inbox', label: t('nav.myWork'), count: unreadTasks, also: '/my-tasks' },
        { to: '/notifications', label: t('nav.notifications'), dot: news },
      ]}
    />
  )
}

export function AgentTabs() {
  const { t } = useI18n()
  const { scope } = useWorkspace()
  return (
    <PageTabs
      tabs={[
        { to: '/agents', label: t('page.agents') },
        { to: '/groups', label: t('page.groups') },
        { to: '/dashboard', label: t('nav.agentDashboard') },
        // Each workspace has its own.
        ...(scope === 'all' ? [] : [{ to: '/agents/instructions', label: t('agentTabs.instructions') }]),
      ]}
    />
  )
}

export function RunTabs() {
  const { t } = useI18n()
  return (
    <PageTabs
      tabs={[
        { to: '/runs', label: t('nav.runs') },
        { to: '/usage', label: t('nav.usage') },
      ]}
    />
  )
}
