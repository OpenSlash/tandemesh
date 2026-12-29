import { workPath } from './work-overview'
import { useWorkspace } from '../lib/workspace'
import { useNavigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { TerminalSquare } from 'lucide-react'
import { api, type Approval, type AttentionItem } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { CURRENT_ROW, useListKeys } from '../lib/list-keys'
import { age, cn } from '../lib/utils'
import { Button } from './ui/button'
import { Badge } from './ui/badge'
import { KeyHints } from './ui/kbd'

// target is where an item is answered, and the copy keys that say what
// the person is asked to do there.
export function target(item: AttentionItem): { to: string; what: string; action: string } {
  if (item.conversationId) return { to: workPath('conversation', item.conversationId), what: `attention.${item.reason}`, action: 'work.open' }
  if (item.terminalId) return { to: workPath('terminal', item.terminalId), what: 'needsYou.terminalWhat', action: 'needsYou.terminalAction' }
  if (item.reason === 'confirm' && item.taskId) {
    return { to: `/tasks/${item.taskId}#decision`, what: 'needsYou.confirmWhat', action: 'needsYou.confirmAction' }
  }
  if (item.reason === 'review' && item.taskId) {
    return { to: `/tasks/${item.taskId}`, what: 'needsYou.reviewWhat', action: 'needsYou.reviewAction' }
  }
  if (item.reason === 'handed_back' && item.taskId) {
    return { to: `/tasks/${item.taskId}`, what: 'needsYou.handedBackWhat', action: 'needsYou.handedBackAction' }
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
  const { setWorkspaceId } = useWorkspace()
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
  // An approval is decided here: the command and its risk are all a
  // person needs, so it does not send them to the run.
  const { data: approvalData } = useQuery({
    queryKey: ['approvals', 'all'],
    queryFn: () => api.approvals('all'),
    refetchInterval: 3000,
  })
  const approvals = new Map<string, Approval>((approvalData?.items ?? []).map((a) => [a.id, a]))
  const decide = useMutation({
    mutationFn: ({ id, decision }: { id: string; decision: 'approved' | 'denied' }) => api.decide(id, decision),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['approvals'] })
      void qc.invalidateQueries({ queryKey: ['attention'] })
    },
  })
  const items = data?.items ?? []
  const keyOf = (item: AttentionItem) => `${item.reason}:${item.ref}`
  const open = (item: AttentionItem) => {
    setWorkspaceId(item.workspaceId)
    navigate(target(item).to, item.reason === 'review' ? { state: { review: true } } : undefined)
  }
  const canDismiss = (item: AttentionItem) => item.reason === 'failed' && !item.taskId
  const withItem = (act: (item: AttentionItem) => void | false) => (key: string) => {
    const item = items.find((one) => keyOf(one) === key)
    return item ? act(item) : false
  }
  const row = useListKeys(items.map(keyOf), {
    open: withItem(open),
    leave: { e: withItem((item) => (canDismiss(item) ? dismiss.mutate(item.ref) : false)) },
  })

  if (error) return <p className="mt-4 text-sm text-err">{String(error.message)}</p>
  if (isLoading) return <p className="mt-6 text-sm text-muted">{t('common.loading')}</p>
  return <>
    {items.length === 0 ? (
      <div className="mt-2 flex flex-col items-center justify-center gap-2 rounded-lg border border-line py-16 text-muted">
        <TerminalSquare className="h-6 w-6 opacity-40" />
        <p className="text-base">{t('runs.nothingNeedsYou')}</p>
      </div>
    ) : (
    <ul className="mt-2 divide-y divide-line overflow-hidden rounded-lg border border-line">
      {items.map((item) => {
        const { to, what, action } = target(item)
        const dismissable = canDismiss(item)
        const approval = item.reason === 'approval' ? approvals.get(item.ref) : undefined
        const risk = approval?.risk?.toLowerCase() || 'medium'
        return (
          <li key={keyOf(item)} {...row(keyOf(item))} className={cn('flex items-center gap-3 px-3 py-2.5 text-base', CURRENT_ROW)}>
            <Badge variant={item.reason === 'review' ? 'ok' : 'warn'}>{t(`attention.${item.reason}`)}</Badge>
            <div className="min-w-0 flex-1">
              <p className="flex items-center gap-2 truncate text-fg/90">
                {item.title}
                {item.guestName && <span className="shrink-0 text-xs text-muted">{t('guests.named', { name: item.guestName })}</span>}
                {approval && (
                  <Badge variant={risk === 'high' ? 'err' : 'warn'}>
                    {t('needsYou.risk', { risk: ['low', 'medium', 'high'].includes(risk) ? t(`risk.${risk}`) : risk })}
                  </Badge>
                )}
              </p>
              {approval?.command ? (
                <pre className="mt-1 truncate font-mono text-sm text-fg/70" title={approval.command}>{approval.command}</pre>
              ) : (
                <p className="mt-0.5 truncate text-sm text-muted" title={item.note || undefined}>{item.note || t(what)}</p>
              )}
            </div>
            <span className="shrink-0 text-xs text-muted">{age(item.since)}</span>
            {dismissable && (
              <Button size="sm" variant="ghost" disabled={dismiss.isPending} onClick={() => dismiss.mutate(item.ref)}>
                {t('needsYou.dismiss')}
              </Button>
            )}
            {approval ? (
              <>
                <Button size="sm" variant="ghost" onClick={() => navigate(to)}>
                  {t('needsYou.openRun')}
                </Button>
                <Button size="sm" disabled={decide.isPending} onClick={() => decide.mutate({ id: approval.id, decision: 'denied' })}>
                  {t('approvals.deny')}
                </Button>
                <Button size="sm" variant="primary" disabled={decide.isPending} onClick={() => decide.mutate({ id: approval.id, decision: 'approved' })}>
                  {t('approvals.approve')}
                </Button>
              </>
            ) : (
              <Button size="sm" variant="primary" onClick={() => open(item)}>
                {t(action)}
              </Button>
            )}
          </li>
        )
      })}
    </ul>)}
    {items.length > 0 && (
      <KeyHints keys={[['J K', t('keys.move')], ['↵', t('keys.open')], ...(items.some(canDismiss) ? [['E', t('needsYou.dismiss')] as const] : [])]} />
    )}
  </>
}
