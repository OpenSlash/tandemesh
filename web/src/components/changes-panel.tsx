import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { GitBranch } from 'lucide-react'
import { api } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Diff } from './direct-changes'
import { FilePreview } from './files-panel'
import { DetailHeader, SidePanel } from './side-panel'

/** What changed in a conversation's folder, beside the conversation. */
export function ChangesPanel({ conversationId, onHide }: { conversationId: string; onHide: () => void }) {
  const { t } = useI18n()
  const client = useQueryClient()
  const [chosen, choose] = useState<{ path: string; untracked: boolean } | null>(null)
  // Git has no patch for an untracked file; its text is read instead.
  const tracked = chosen && !chosen.untracked ? chosen.path : ''
  const { data, error, isPending, isPlaceholderData } = useQuery({
    queryKey: ['direct-changes', 'conversations', conversationId, tracked],
    queryFn: ({ signal }) => api.directChanges('conversations', conversationId, tracked, signal),
    // The list stays up while a patch loads; a patch only shows for its own path.
    placeholderData: (previous) => previous,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })
  const patch = data?.patch?.path === tracked ? data.patch : undefined
  const refresh = () => {
    void client.invalidateQueries({ queryKey: ['direct-changes', 'conversations', conversationId] })
    void client.invalidateQueries({ queryKey: ['conversation-files', conversationId, 'file'] })
  }

  const list = isPending ? (
    <p role="status" className="px-3 py-1 text-muted">{t('common.loading')}</p>
  ) : error && !data ? (
    <p role="alert" className="px-3 py-1 text-err">{errorMessage(error)}</p>
  ) : data && (
    <>
      {data.repository && (
        <div className="flex items-center gap-1.5 px-3 py-1 text-muted" title={t('directGit.shared')}>
          <GitBranch className="h-3.5 w-3.5 shrink-0" />
          <span className="min-w-0 truncate">{data.branch || t('directGit.detached')} · {data.head?.slice(0, 8) || t('directGit.unborn')}</span>
        </div>
      )}
      {data.truncated && <p className="px-3 py-1 text-warn">{t('directGit.truncated')}</p>}
      {!data.repository ? <p className="px-3 py-1 text-muted">{t('directGit.none')}</p>
        : !data.files.length && !data.truncated && <p className="px-3 py-1 text-muted">{t('directGit.clean')}</p>}
      {data.files.map(({ path, status }) => {
        const slash = path.lastIndexOf('/') + 1
        const untracked = status === '??'
        return (
          <button key={`${status}:${path}`} type="button" title={path} aria-pressed={chosen?.path === path}
            onClick={() => choose({ path, untracked })}
            className={cn('flex w-full items-center gap-2 px-3 py-[3px] text-left hover:bg-panel2', chosen?.path === path && 'bg-panel2 text-fg')}>
            <span className={cn('w-5 shrink-0 font-mono text-[11px]', untracked ? 'text-ok' : status.includes('D') ? 'text-err' : 'text-warn')}
              title={untracked ? t('directGit.new') : undefined}>{status}</span>
            <span className="shrink-0 max-w-full truncate">{path.slice(slash)}</span>
            <span className="min-w-0 flex-1 truncate text-[10.5px] text-muted">{path.slice(0, Math.max(0, slash - 1))}</span>
          </button>
        )
      })}
    </>
  )

  const close = () => choose(null)
  const detail = chosen && (chosen.untracked ? (
    <FilePreview key={chosen.path} conversationId={conversationId} path={chosen.path} onClose={close} />
  ) : (
    <>
      <DetailHeader path={chosen.path} onClose={close} />
      <div className="min-h-0 flex-1 space-y-3 overflow-auto p-3 text-[12px] text-muted">
        {error ? <p role="alert" className="text-err">{errorMessage(error)}</p>
          : isPlaceholderData ? <p role="status">{t('common.loading')}</p>
          : !patch?.staged && !patch?.unstaged ? <p>{t('directGit.missing')}</p>
          : <>
              {patch.truncated && <p className="text-warn">{t('directGit.truncated')}</p>}
              {patch.staged && <Diff title={t('directGit.staged')} text={patch.staged} />}
              {patch.unstaged && <Diff title={t('directGit.unstaged')} text={patch.unstaged} />}
            </>}
      </div>
    </>
  ))

  return (
    <SidePanel title={t('directGit.title')} subtitle={data?.cwd ?? ''} hideLabel={t('directGit.hide')}
      onRefresh={refresh} onHide={onHide} list={list} detail={detail} />
  )
}
