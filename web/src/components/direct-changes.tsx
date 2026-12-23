import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { GitBranch, GitCompare, RefreshCw } from 'lucide-react'
import { api, type ChangesSource } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Button } from './ui/button'
import { Dialog, DialogContent, DialogTrigger } from './ui/dialog'

type Props = { source: ChangesSource; id: string }

export function DirectChanges(props: Props) {
  const { t } = useI18n()
  return (
    <Dialog key={`${props.source}:${props.id}`}>
      <DialogTrigger asChild>
        <Button size="sm" variant="ghost" title={t('directGit.title')} aria-label={t('directGit.title')}>
          <GitCompare className="h-3.5 w-3.5" />
          <span className="hidden @[48rem]/term:inline">{t('directGit.title')}</span>
        </Button>
      </DialogTrigger>
      <DialogContent title={t('directGit.title')} description={t('directGit.shared')} className="w-[1080px]">
        <ChangesBrowser {...props} />
      </DialogContent>
    </Dialog>
  )
}

// Mounted only while the dialog is open. Each patch response includes a fresh
// file list; never pair a previous file's patch with a new selection.
function ChangesBrowser({ source, id }: Props) {
  const { t } = useI18n()
  const [file, select] = useState('')
  const { data, error, isFetching, refetch } = useQuery({
    queryKey: ['direct-changes', source, id, file],
    queryFn: ({ signal }) => api.directChanges(source, id, file, signal),
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })
  const patch = data?.patch?.path === file ? data.patch : undefined
  return (
    <div className="space-y-3 text-base text-muted" aria-busy={isFetching}>
      <div className="flex items-center gap-3">
        <div className="min-w-0 flex-1 break-all">
          <div className="font-mono text-fg">{data?.cwd}</div>
          {data?.repository && <div className="flex items-center gap-2">
            <GitBranch className="h-3.5 w-3.5 shrink-0" />
            {data.branch || t('directGit.detached')} · {data.head?.slice(0, 8) || t('directGit.unborn')}
          </div>}
        </div>
        <Button size="sm" onClick={() => void refetch()} disabled={isFetching}>
          <RefreshCw className="h-3.5 w-3.5" />{t('directGit.refresh')}
        </Button>
      </div>
      {isFetching ? <p role="status">{t('common.loading')}</p> : error ? (
        <p role="alert" className="text-err">{errorMessage(error)}</p>
      ) : data && <>
        {(data.truncated || patch?.truncated) && <p className="text-warn">{t('directGit.truncated')}</p>}
        {!data.repository ? <p>{t('directGit.none')}</p> : !data.files.length && !data.truncated ? (
          <p>{t('directGit.clean')}</p>
        ) : (
          <div className="grid gap-3 md:grid-cols-[minmax(180px,28%)_minmax(0,1fr)]">
            <div className="max-h-[24vh] overflow-auto md:max-h-[60vh]">
              <div className="mb-2">{t('directGit.files')} · {data.files.length}</div>
              {data.files.map(({ path, status }) => (
                <button key={`${status}:${path}`} disabled={status === '??'} aria-pressed={file === path && status !== '??'}
                  className="flex w-full gap-2 rounded px-2 py-1.5 text-left font-mono hover:bg-panel2 disabled:opacity-65 aria-pressed:bg-panel2 aria-pressed:text-fg"
                  onClick={() => select(path)}>
                  <span className="text-accent">{status}</span>
                  <span className="whitespace-pre-wrap break-all">{path}
                    {status === '??' && <small className="block font-sans">{t('directGit.untracked')}</small>}
                  </span>
                </button>
              ))}
            </div>
            <div key={file} className="min-w-0 max-h-[60vh] space-y-3 overflow-auto">
              {file && <div className="break-all font-mono text-fg">{file}</div>}
              {!file ? t('directGit.pick') : !patch?.staged && !patch?.unstaged ? t('directGit.missing') : <>
                {patch.staged && <Diff title={t('directGit.staged')} text={patch.staged} />}
                {patch.unstaged && <Diff title={t('directGit.unstaged')} text={patch.unstaged} />}
              </>}
            </div>
          </div>
        )}
      </>}
    </div>
  )
}

/** Git's status letters for a file, coloured by what happened to it. */
export function ChangeStatus({ status, className }: { status: string; className?: string }) {
  const { t } = useI18n()
  const untracked = status === '??'
  return (
    <span className={cn('shrink-0 font-mono text-xs', untracked ? 'text-ok' : status.includes('D') ? 'text-err' : 'text-warn', className)}
      title={untracked ? t('directGit.new') : undefined}>{status.replace('.', '')}</span>
  )
}

export function Diff({ title, text }: { title: string; text: string }) {
  return <section>
    <h3 className="mb-1 font-medium text-fg">{title}</h3>
    <pre className="overflow-x-auto rounded bg-panel2 p-2 text-sm">{text.split('\n').map((line, i) => (
      <span key={i} className={line.startsWith('+') ? 'text-ok' : line.startsWith('-') ? 'text-err' : 'text-fg'}>{line}{'\n'}</span>
    ))}</pre>
  </section>
}
