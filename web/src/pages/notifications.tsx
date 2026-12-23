import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { Bell, Check, CheckCheck } from 'lucide-react'
import { api } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { useI18n, formatDateTime } from '../lib/i18n'
import { Button } from '../components/ui/button'
import { InboxTabs } from '../components/page-tabs'
import { usePagedList } from '../lib/use-paged'
import { cn } from '../lib/utils'
import { Select } from '../components/ui/select'
import { systemAlertsSupported } from '../components/work-overview'

// The plane titles a notification with what it is about; what happened is
// its type, worded here in the reader's language.
const WORDED = new Set(['run.succeeded', 'automation.recovered', 'group.succeeded', 'terminal.error'])

function noticeTitle(t: (key: string, vars?: Record<string, string>) => string, item: { type: string; title: string }) {
  return WORDED.has(item.type) ? t(`notice.${item.type}`, { subject: item.title }) : item.title
}

export default function NotificationsPage() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { workspaces } = useWorkspace()
  const [scope, setScope] = useState('all')
  // Unread first: what has been read is only a click away, not in the way.
  const [tab, setTab] = useState<'unread' | 'all'>('unread')
  const { items, isLoading, hasMore, loadingMore, loadMore } = usePagedList(
    ['notifications', 'list', scope, tab],
    (cursor) =>
      api
        .notifications(scope, { cursor, unread: tab === 'unread' })
        .then((page) => ({ items: page.notifications, nextCursor: page.nextCursor })),
    { refetchInterval: 15000 },
  )
  const refresh = () => qc.invalidateQueries({ queryKey: ['notifications'] })
  const markRead = useMutation({ mutationFn: (id: string) => api.markNotificationRead(id), onSuccess: refresh })
  const markAllRead = useMutation({ mutationFn: () => api.markAllNotificationsRead(scope), onSuccess: refresh })
  const hasUnread = items.some((item) => !item.readAt)

  return (
    <div className="px-6 py-5">
      <InboxTabs />
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">{t('nav.notifications')}</h1>
          <p className="mt-0.5 text-sm text-muted">
            {t('notifications.hint')}
          </p>
        </div>
        <div className="flex items-center gap-3">
          {systemAlertsSupported && (
            <Link to="/settings/general" className="text-sm text-muted hover:text-fg">
              {t('work.alerts')}
            </Link>
          )}
          <Select
            size="sm"
            value={scope}
            onChange={setScope}
          >
            <option value="all">{t('shell.allWorkspaces')}</option>
            {workspaces.map((workspace) => (
              <option key={workspace.id} value={workspace.id}>
                {workspace.name}
              </option>
            ))}
          </Select>
        </div>
      </div>

      <div className="mt-4 flex items-center gap-4 border-b border-line">
        {(['unread', 'all'] as const).map((value) => (
          <button
            key={value}
            onClick={() => setTab(value)}
            className={cn(
              '-mb-px border-b-2 px-0.5 pb-2 text-sm',
              tab === value ? 'border-accent2 text-fg' : 'border-transparent text-muted hover:text-fg',
            )}
          >
            {value === 'unread' ? t('notifications.unread') : t('common.all')}
          </button>
        ))}
        <Button
          size="sm"
          variant="ghost"
          className="mb-1 ml-auto"
          disabled={!hasUnread || markAllRead.isPending}
          onClick={() => markAllRead.mutate()}
        >
          <CheckCheck className="h-3.5 w-3.5" /> {t('notifications.markAllRead')}
        </Button>
      </div>

      <div className="mt-3 flex flex-col gap-2">
        {items.length === 0 && !isLoading && (
          <div className="rounded-lg border border-line bg-panel px-4 py-10 text-center text-base text-muted">
            <Bell className="mx-auto mb-2 h-5 w-5 opacity-50" />
            {t(tab === 'unread' ? 'notifications.noUnread' : 'notifications.empty')}
          </div>
        )}
        {items.map((item) => (
          <div
            key={item.id}
            className={cn(
              'flex items-start gap-3 rounded-lg border px-4 py-3',
              item.readAt ? 'border-line/60 opacity-60' : 'border-line2 bg-panel',
            )}
          >
            <span
              title={item.readAt ? undefined : t('notifications.unread')}
              className={cn('mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full', !item.readAt && 'bg-fg')}
            />
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-2">
                <span className="text-base font-medium">{noticeTitle(t, item)}</span>
              </div>
              {item.body && <p className="mt-0.5 whitespace-pre-wrap text-sm text-muted">{item.body}</p>}
              <div className="mt-1 flex items-center gap-3 text-xs text-dim">
                <span>{formatDateTime(item.createdAt)}</span>
                {item.link && (
                  <Link
                    to={item.link}
                    className="text-fg hover:underline"
                    onClick={() => !item.readAt && markRead.mutate(item.id)}
                  >
                    {t('notifications.open')}
                  </Link>
                )}
              </div>
            </div>
            {!item.readAt && (
              <button
                title={t('inbox.markRead')}
                aria-label={t('inbox.markRead')}
                className="shrink-0 rounded p-1 text-muted hover:bg-panel2 hover:text-fg"
                onClick={() => markRead.mutate(item.id)}
              >
                <Check className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
        ))}
      </div>
      {hasMore && (
        <div className="mt-3 flex justify-center">
          <Button size="sm" onClick={loadMore} disabled={loadingMore}>
            {loadingMore ? t('common.loading') : t('common.loadMore')}
          </Button>
        </div>
      )}
    </div>
  )
}
