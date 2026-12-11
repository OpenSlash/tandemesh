import { useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { Bell } from 'lucide-react'
import { api } from '../lib/api'
import { useWorkspace } from '../lib/workspace'
import { useI18n } from '../lib/i18n'
import { Button } from '../components/ui/button'
import { usePagedList } from '../lib/use-paged'

export default function NotificationsPage() {
  const { t } = useI18n()
  const qc = useQueryClient()
  const { workspaces } = useWorkspace()
  const [scope, setScope] = useState('all')
  const { items, hasMore, loadingMore, loadMore } = usePagedList(
    ['notifications', scope],
    (cursor) => api.notifications(scope, { cursor }).then((page) => ({ items: page.notifications, nextCursor: page.nextCursor })),
    { refetchInterval: 15000 },
  )
  // Seeing the list reads it. What was new stays marked until the page is left.
  const fresh = useRef(new Set<string>())
  const unread = items.filter((item) => !item.readAt).map((item) => item.id).join()
  if (unread) for (const id of unread.split(',')) fresh.current.add(id)
  useEffect(() => {
    if (!unread) return
    api.markAllNotificationsRead(scope).then(
      () => qc.invalidateQueries({ queryKey: ['notifications'] }),
      () => {},
    )
  }, [unread, scope, qc])

  return (
    <div className="mx-auto max-w-[900px] px-6 py-5">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-[16px] font-semibold">{t('nav.notifications')}</h1>
          <p className="mt-0.5 text-[12px] text-muted">
            {t('notifications.hint')}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <select
            value={scope}
            onChange={(event) => setScope(event.target.value)}
            className="h-7 rounded-md border border-line2 bg-panel px-2 text-[11.5px] text-fg"
          >
            <option value="all">{t('shell.allWorkspaces')}</option>
            {workspaces.map((workspace) => (
              <option key={workspace.id} value={workspace.id}>
                {workspace.name}
              </option>
            ))}
          </select>
        </div>
      </div>

      <div className="mt-4 flex flex-col gap-2">
        {items.length === 0 && (
          <div className="rounded-lg border border-line bg-panel px-4 py-10 text-center text-[13px] text-muted">
            <Bell className="mx-auto mb-2 h-5 w-5 opacity-50" />
            {t('notifications.empty')}
          </div>
        )}
        {items.map((item) => (
          <div
            key={item.id}
            className={`flex items-start gap-3 rounded-lg border px-4 py-3 ${
              fresh.current.has(item.id) ? 'border-accent/40 bg-panel' : 'border-line bg-panel/50'
            }`}
          >
            <span
              className={`mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full ${
                fresh.current.has(item.id) ? 'bg-fg' : 'bg-transparent'
              }`}
            />
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-2">
                <span className="text-[13px] font-medium">{item.title}</span>
              </div>
              {item.body && <p className="mt-0.5 whitespace-pre-wrap text-[12px] text-muted">{item.body}</p>}
              <div className="mt-1 flex items-center gap-3 text-[11px] text-muted/60">
                <span>{new Date(item.createdAt).toLocaleString()}</span>
                {item.link && (
                  <Link to={item.link} className="text-fg hover:underline">
                    {t('notifications.open')}
                  </Link>
                )}
              </div>
            </div>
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
