import { Link, useSearchParams } from 'react-router-dom'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'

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
    <div className="mt-4 flex items-center gap-4 border-b border-line">
      {tabs.map((tab) => (
        <Link
          key={tab.value}
          to={tab.to}
          aria-current={current === tab.value ? 'page' : undefined}
          className={cn(
            '-mb-px flex items-center gap-1.5 border-b-2 px-0.5 pb-2 text-sm',
            current === tab.value ? 'border-accent2 text-fg' : 'border-transparent text-muted hover:text-fg',
          )}
        >
          {t(tab.labelKey)}
          {count && tab.value !== 'assigned' && <span className="rounded bg-panel2 px-1 text-xs text-muted">{count(tab.value)}</span>}
        </Link>
      ))}
    </div>
  )
}
