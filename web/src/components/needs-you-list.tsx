import { useNavigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { TerminalSquare } from 'lucide-react'
import { api, type AttentionItem } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { age } from '../lib/utils'
import { Button } from './ui/button'

// target is where an item is answered, and the copy keys that say what
// the person is asked to do there.
function target(item: AttentionItem): { to: string; what: string; action: string } {
  if (item.reason === 'confirm' && item.taskId) {
    return { to: `/tasks/${item.taskId}#decision`, what: 'needsYou.confirmWhat', action: 'needsYou.confirmAction' }
  }
  if (item.reason === 'failed' && item.taskId) {
    return { to: `/tasks/${item.taskId}`, what: 'needsYou.groupFailedWhat', action: 'needsYou.groupFailedAction' }
  }
  if ((item.reason === 'question' || item.reason === 'terminal') && item.sessionId) {
    return { to: `/sessions/${item.sessionId}`, what: `needsYou.${item.reason}What`, action: `needsYou.${item.reason}Action` }
  }
  return { to: item.runId ? `/runs/${item.runId}` : '/runs', what: `needsYou.${item.reason}What`, action: `needsYou.${item.reason}Action` }
}

/** NeedsYouList lists what waits on the person, each with what to do and where. */
export function NeedsYouList() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const { data, isLoading, error } = useQuery({
    queryKey: ['attention', 'all', 'mine'],
    queryFn: () => api.attention('all', true),
    refetchInterval: 3000,
  })
  // A failed run only reports; once read it leaves the list.
  const dismiss = useMutation({
    mutationFn: (id: string) => api.markNotificationRead(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['attention'] }),
  })
  const items = data?.items ?? []

  if (error) return <p className="mt-4 text-[12px] text-err">{String(error.message)}</p>
  if (isLoading) return <p className="mt-6 text-[12px] text-muted">{t('common.loading')}</p>
  if (items.length === 0) {
    return (
      <div className="mt-2 flex flex-col items-center justify-center gap-2 rounded-lg border border-line py-16 text-muted">
        <TerminalSquare className="h-6 w-6 opacity-40" />
        <p className="text-[13px]">{t('runs.nothingNeedsYou')}</p>
      </div>
    )
  }
  return (
    <ul className="mt-2 divide-y divide-line overflow-hidden rounded-lg border border-line">
      {items.map((item) => {
        const { to, what, action } = target(item)
        const dismissable = item.reason === 'failed' && !item.taskId
        return (
          <li key={`${item.reason}:${item.ref}`} className="flex items-center gap-3 px-3 py-2.5 text-[12.5px]">
            <span className="shrink-0 rounded bg-warn/15 px-1.5 py-0.5 text-[10.5px] text-warn">{t(`attention.${item.reason}`)}</span>
            <div className="min-w-0 flex-1">
              <p className="truncate text-fg/90">{item.title}</p>
              <p className="mt-0.5 text-[11.5px] text-muted">{t(what)}</p>
            </div>
            <span className="shrink-0 text-[11px] text-muted">{age(item.since)}</span>
            {dismissable && (
              <Button size="sm" variant="ghost" disabled={dismiss.isPending} onClick={() => dismiss.mutate(item.ref)}>
                {t('needsYou.dismiss')}
              </Button>
            )}
            <Button size="sm" variant="primary" onClick={() => navigate(to)}>
              {t(action)}
            </Button>
          </li>
        )
      })}
    </ul>
  )
}
