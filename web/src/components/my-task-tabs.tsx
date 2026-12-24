import { useSearchParams } from 'react-router-dom'
import { useI18n } from '../lib/i18n'
import { NavTab, NavTabs } from './ui/nav-tabs'

export const TRIAGE_TABS = [
  { value: 'inbox', labelKey: 'inbox.tabInbox' },
  { value: 'later', labelKey: 'inbox.tabLater' },
  { value: 'cleared', labelKey: 'inbox.tabCleared' },
]

/** My tasks: the piles they are sorted into, and every task assigned to you. */
export function MyTaskTabs({ current, count }: { current: string; count?: (tab: string) => number }) {
  const { t } = useI18n()
  const [searchParams] = useSearchParams()
  const link = (path: string, tab?: string) => {
    const params = new URLSearchParams()
    const workspace = searchParams.get('workspace')
    if (workspace) params.set('workspace', workspace)
    if (tab) params.set('tab', tab)
    return params.size ? `${path}?${params}` : path
  }
  const tabs = [
    ...TRIAGE_TABS.map((tab) => ({ ...tab, to: link('/inbox', tab.value === 'inbox' ? undefined : tab.value) })),
    { value: 'assigned', labelKey: 'myWork.assigned', to: link('/my-tasks') },
  ]
  return (
    <NavTabs className="mt-4 gap-4">
      {tabs.map((tab) => (
        <NavTab key={tab.value} to={tab.to} active={current === tab.value} className="px-0.5 pb-2 pt-0 text-sm">
          {t(tab.labelKey)}
          {count && tab.value !== 'assigned' && <span className="rounded bg-panel2 px-1 text-xs text-muted">{count(tab.value)}</span>}
        </NavTab>
      ))}
    </NavTabs>
  )
}
